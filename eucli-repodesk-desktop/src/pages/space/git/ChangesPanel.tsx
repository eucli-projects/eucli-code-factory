import * as React from 'react'
import type { Call } from '../../../api/methods.ts'
import type { GitFileChange, GitWorktreeStatus } from '../../../api/types.ts'
import { useGitData } from '../../../hooks/useGitData.ts'
import { POLL } from '../../../hooks/usePolling.ts'
import { useWindowActive } from '../../../shell/useWindowActive.ts'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { FileEntryIcon } from '../files/FileEntryIcon.tsx'
import { FileDiffList } from './DiffFile.tsx'
import type { DiffLayoutMode } from './diffLayoutModel.ts'
import { useFileContents } from './FileDiffView.tsx'
import { KindBadge } from './KindBadge.tsx'

/** Picked 记下选中的是哪个文件、属于哪一组：同名文件可能同时出现在两组里。 */
export type PickedChange = { kind: 'staged' | 'unstaged'; path: string }

export type ResolvedChange = { kind: 'staged' | 'unstaged'; change: GitFileChange }

/**
 * useChangesPanelState 托管工作区未提交改动的数据轮询与选中态：
 * 仅在当前处于未提交改动视图且窗口活跃时轮询，避免后台空转。
 */
export function useChangesPanelState(params: {
  space: string
  repo?: string
  call: Call
  target: string
  head: string
  version: number
  enabled: boolean
}) {
  const { space, repo, call, target, head, version, enabled } = params
  const active = useWindowActive()
  const [tick, setTick] = React.useState(0)
  const [picked, setPicked] = React.useState<PickedChange | null>(null)

  React.useEffect(() => {
    if (!enabled || head === '' || !active) return
    const timer = setInterval(() => setTick(n => n + 1), POLL.gitStatus)
    return () => clearInterval(timer)
  }, [active, enabled, head])

  const status = useGitData<GitWorktreeStatus>(
    () => call('gitview.status', { space, repo, target }),
    [space, repo ?? '', target, version, tick].join('|'),
    enabled && head !== '',
  )

  const chosen = status.data && picked ? findPicked(status.data, picked) : undefined
  return { status, picked, setPicked, tick, chosen }
}

/** ChangesSideBody 渲染中栏滚动区内的已暂存 / 未暂存文件分组与加载、空态。 */
export function ChangesSideBody(props: {
  status: ReturnType<typeof useGitData<GitWorktreeStatus>>
  picked: PickedChange | null
  onPick: (picked: PickedChange) => void
}): JSX.Element {
  const { status, picked, onPick } = props
  if (status.error) return <ErrorBanner error={status.error} onRetry={status.refresh} />
  if (!status.data) return <p className="cc-muted">正在读取工作区状态…</p>
  const data = status.data
  if (data.staged.length === 0 && data.unstaged.length === 0) {
    return <EmptyState title="工作区是干净的" detail="这个分支没有未提交的改动。" />
  }
  return (
    <>
      <FileGroup title="已暂存" files={data.staged} kind="staged" picked={picked} onPick={onPick} />
      <FileGroup title="未暂存" files={data.unstaged} kind="unstaged" picked={picked} onPick={onPick} />
    </>
  )
}

/** ChangesMainDetail 渲染右侧选中文件的实时 diff。 */
export function ChangesMainDetail(props: {
  space: string
  repo?: string
  target: string
  version: number
  tick: number
  chosen: ResolvedChange | undefined
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
}): JSX.Element {
  const {
    space,
    repo,
    target,
    version,
    tick,
    chosen,
    diffLayout,
    wordWrap,
    onChangeDiffLayout,
    onToggleWordWrap,
  } = props
  if (!chosen) {
    return <p className="cc-muted">左侧选一个文件，这里显示它的改动。</p>
  }
  return (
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
  )
}

/** findPicked 按选中的组与路径取出文件；改动消失时返回 undefined，界面自动回到提示语。 */
function findPicked(data: GitWorktreeStatus, picked: PickedChange): ResolvedChange | undefined {
  const list = picked.kind === 'staged' ? data.staged : data.unstaged
  const change = list.find(item => item.path === picked.path)
  return change ? { kind: picked.kind, change } : undefined
}

/** FileGroup 是一组文件的列表：标题带数量，下面一行一个文件。 */
function FileGroup(props: {
  title: string
  files: GitFileChange[]
  kind: 'staged' | 'unstaged'
  picked: PickedChange | null
  onPick: (picked: PickedChange) => void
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
                  <FileEntryIcon name={file.path} kind="file" size={15} className="cc-git-history__file-icon" />
                  <span className="cc-git-history__file-path">
                    {file.oldPath ? `${file.oldPath} → ${file.path}` : file.path}
                  </span>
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
