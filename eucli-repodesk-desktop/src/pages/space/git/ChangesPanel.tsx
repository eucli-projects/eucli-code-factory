import * as React from 'react'
import type { Call } from '../../../api/methods.ts'
import type { GitFileChange, GitWorktreeStatus } from '../../../api/types.ts'
import { useGitData } from '../../../hooks/useGitData.ts'
import { POLL } from '../../../hooks/usePolling.ts'
import { useWindowActive } from '../../../shell/useWindowActive.ts'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { FileDiffList } from './DiffFile.tsx'
import type { DiffLayoutMode } from './diffLayoutModel.ts'
import { KindBadge } from './KindBadge.tsx'
import { useFileContents } from './FileDiffView.tsx'

export type ChangesPanelProps = {
  space: string
  repo?: string
  call: Call
  target: string
  head: string
  version: number
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
  sideHeader?: React.ReactNode
}

/**
 * ChangesPanel 是未提交改动，结构跟提交历史一致：左栏一行一个文件，右侧只看选中的那个。
 *
 * 已暂存列在上、未暂存列在下，两组各自成段；未跟踪的文件归在未暂存里，种类为新增。
 * 已暂存是 HEAD 到暂存区，未暂存是暂存区到工作树。
 */
export function ChangesPanel(props: ChangesPanelProps): JSX.Element {
  const {
    space,
    repo,
    call,
    target,
    head,
    version,
    diffLayout,
    wordWrap,
    onChangeDiffLayout,
    onToggleWordWrap,
    sideHeader,
  } = props
  // 工作区里的文件改动不动 .git，服务器不会主动通知，所以在看的时候自己定期问一次。
  // 没人看这个页签就不发请求；窗口不在前台也停。
  const active = useWindowActive()
  const [tick, setTick] = React.useState(0)
  const [picked, setPicked] = React.useState<Picked | null>(null)

  React.useEffect(() => {
    if (head === '' || !active) return
    const timer = setInterval(() => setTick(n => n + 1), POLL.gitStatus)
    return () => clearInterval(timer)
  }, [active, head])

  const status = useGitData<GitWorktreeStatus>(
    () => call('gitview.status', { space, repo, target }),
    [space, repo ?? '', target, version, tick].join('|'),
    head !== '',
  )

  const data = status.data
  const chosen = data && picked ? findPicked(data, picked) : undefined
  return (
    <div className="cc-git">
      <aside className="cc-git__side">
        {sideHeader}
        <div className="cc-git__side-body">
          {status.error ? (
            <ErrorBanner error={status.error} onRetry={status.refresh} />
          ) : !data ? (
            <p className="cc-muted">正在读取工作区状态…</p>
          ) : data.staged.length === 0 && data.unstaged.length === 0 ? (
            <EmptyState title="工作区是干净的" detail="这个分支没有未提交的改动。" />
          ) : (
            <>
              <FileGroup
                title="已暂存"
                files={data.staged}
                kind="staged"
                picked={picked}
                onPick={setPicked}
              />
              <FileGroup
                title="未暂存"
                files={data.unstaged}
                kind="unstaged"
                picked={picked}
                onPick={setPicked}
              />
            </>
          )}
        </div>
      </aside>
      <div className="cc-git__main">
        {chosen ? (
          <SingleChange
            space={space}
            repo={repo}
            target={target}
            kind={chosen.kind}
            change={chosen.change}
            refreshKey={`${version}:${tick}:${chosen.change.stats?.added ?? ''}:${chosen.change.stats?.removed ?? ''}`}
            diffLayout={diffLayout}
            wordWrap={wordWrap}
            onChangeDiffLayout={onChangeDiffLayout}
            onToggleWordWrap={onToggleWordWrap}
          />
        ) : (
          <p className="cc-muted">左侧选一个文件，这里显示它的改动。</p>
        )}
      </div>
    </div>
  )
}

/** Picked 记下选中的是哪个文件、属于哪一组：同名文件可能同时出现在两组里。 */
type Picked = { kind: 'staged' | 'unstaged'; path: string }

/** findPicked 按选中的组与路径取出文件；改动消失时返回 undefined，界面自动回到提示语。 */
function findPicked(data: GitWorktreeStatus, picked: Picked): { kind: 'staged' | 'unstaged'; change: GitFileChange } | undefined {
  const list = picked.kind === 'staged' ? data.staged : data.unstaged
  const change = list.find(item => item.path === picked.path)
  return change ? { kind: picked.kind, change } : undefined
}

/** FileGroup 是一组文件的列表：标题带数量，下面一行一个文件。 */
function FileGroup(props: {
  title: string
  files: GitFileChange[]
  kind: 'staged' | 'unstaged'
  picked: Picked | null
  onPick: (picked: Picked) => void
}): JSX.Element {
  const { title, files, kind, picked, onPick } = props
  return (
    <section className="cc-git-changes__section">
      <h3 className="cc-git-changes__title">
        {title}（{files.length}）
      </h3>
      {files.length === 0 ? (
        <p className="cc-muted">没有内容</p>
      ) : (
        <ul className="cc-git-history__files">
          {files.map(file => {
            const active = picked?.kind === kind && picked.path === file.path
            return (
              <li key={kind + file.path}>
                <button
                  type="button"
                  className={`cc-git-history__file${active ? ' cc-git-history__file--active' : ''}`}
                  onClick={() => onPick({ kind, path: file.path })}
                  title={file.path}
                >
                  <KindBadge change={file} />
                  <span className="cc-git-history__file-path">{file.oldPath ? `${file.oldPath} → ${file.path}` : file.path}</span>
                  <span className="cc-git-history__file-stats">
                    {file.stats ? (
                      <>
                        <span className="cc-git-file__add">+{file.stats.added}</span>
                        <span className="cc-git-file__del">−{file.stats.removed}</span>
                      </>
                    ) : (
                      <span className="cc-muted">{file.binary ? '二进制' : '—'}</span>
                    )}
                  </span>
                </button>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

/** SingleChange 只取并渲染选中的那一个文件，并在工作区持续改动时原地刷新 diff 内容。 */
function SingleChange(props: {
  space: string
  repo?: string
  target: string
  kind: 'staged' | 'unstaged'
  change: GitFileChange
  refreshKey: string
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
}): JSX.Element {
  const {
    space,
    repo,
    target,
    kind,
    change,
    refreshKey,
    diffLayout,
    wordWrap,
    onChangeDiffLayout,
    onToggleWordWrap,
  } = props
  const { path, oldPath, kind: changeKind, binary, stats } = change
  const added = stats?.added
  const removed = stats?.removed
  // 按值稳定单文件引用：2s 状态轮询返回新对象但文件元信息未变时，避免无意义重算 diff。
  const files = React.useMemo<GitFileChange[]>(
    () => [
      {
        path,
        oldPath,
        kind: changeKind,
        binary,
        stats: added !== undefined && removed !== undefined ? { added, removed } : undefined,
      },
    ],
    [path, oldPath, changeKind, binary, added, removed],
  )
  const contents = useFileContents(space, repo, kind, target, '', files, refreshKey)
  return (
    <FileDiffList
      changes={files}
      contents={contents.entries}
      loading={contents.loading}
      diffLayout={diffLayout}
      wordWrap={wordWrap}
      onChangeDiffLayout={onChangeDiffLayout}
      onToggleWordWrap={onToggleWordWrap}
    />
  )
}
