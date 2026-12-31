import * as React from 'react'
import { useCall } from '../../../backend/BackendProvider.tsx'
import type { GitCommitDetail, GitFileChange } from '../../../api/types.ts'
import { useGitData } from '../../../hooks/useGitData.ts'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { Mono } from '../../../ui/Mono.tsx'
import { FileEntryIcon } from '../files/FileEntryIcon.tsx'
import { FileDiffList } from './DiffFile.tsx'
import type { DiffLayoutMode } from './diffLayoutModel.ts'
import { useFileContents } from './FileDiffView.tsx'
import { formatCommitTime } from './filePair.ts'
import { KindBadge } from './KindBadge.tsx'

type CommitPage = {
  commits: {
    id: string
    parents: string[]
    author: string
    email: string
    time: number
    summary: string
  }[]
  hasMore: boolean
}

/** 被选中的位置：哪一条提交、哪一个文件。文件为空表示只看提交概要。 */
export type Selection = {
  commit: string
  file: string
}

export type HistoryPanelProps = {
  space: string
  repo?: string
  target: string
  version: number
  selection: Selection
  onSelect: (selection: Selection) => void
}

const PAGE = 60

/**
 * HistoryPanel 是分支的提交历史，两级展开：点提交展开它的文件清单，点文件选中它。
 *
 * 提交本身不再有「选中高亮」这个状态——它只是展开与收起。
 * 文件清单在这里就列全，但只是文字行，不读内容；右侧只渲染被点中的那一个文件。
 * 这样一次改上千个文件时，左侧再长也只是列表，右侧始终只画一个。
 */
export function HistoryPanel(props: HistoryPanelProps): JSX.Element {
  const { space, repo, target, version, selection, onSelect } = props
  const call = useCall()
  const [limit, setLimit] = React.useState(PAGE)
  const [expanded, setExpanded] = React.useState<string>('')

  // 换目标时把已加载的页数收回去，避免把上一个分支的数量带过来。
  React.useEffect(() => {
    setLimit(PAGE)
    setExpanded('')
  }, [space, repo, target])

  const page = useGitData<CommitPage>(
    () => call('gitview.log', { space, repo, target, limit }),
    [space, repo ?? '', target, version, limit].join('|'),
  )

  if (page.error) return <ErrorBanner error={page.error} onRetry={page.refresh} />
  if (!page.data) return <p className="cc-muted">正在读取提交历史…</p>
  if (page.data.commits.length === 0) return <p className="cc-muted">这个分支还没有提交。</p>

  return (
    <div className="cc-git-history">
      <ul className="cc-git-history__list" aria-label="提交历史">
        {page.data.commits.map(commit => {
          const open = expanded === commit.id
          return (
            <li key={commit.id} className="cc-git-history__entry">
              <button
                type="button"
                aria-expanded={open}
                className={`cc-git-history__item${open ? ' cc-git-history__item--open' : ''}`}
                onClick={() => setExpanded(open ? '' : commit.id)}
                title={commit.id}
              >
                <span className="cc-git-history__caret" aria-hidden="true">
                  {open ? '▾' : '▸'}
                </span>
                <span className="cc-git-history__summary">{commit.summary || '（无提交说明）'}</span>
                <span className="cc-git-history__meta">
                  <Mono>{commit.id.slice(0, 7)}</Mono>
                  <span>{commit.author}</span>
                  <span>{formatCommitTime(commit.time)}</span>
                  {commit.parents.length > 1 ? (
                    <span className="cc-git-history__merge">合并 {commit.parents.length} 个父提交</span>
                  ) : null}
                </span>
              </button>
              {open ? (
                <CommitFiles
                  space={space}
                  repo={repo}
                  commit={commit.id}
                  selectedFile={selection.commit === commit.id ? selection.file : ''}
                  onSelectFile={file => onSelect({ commit: commit.id, file })}
                />
              ) : null}
            </li>
          )
        })}
      </ul>
      {page.data.hasMore ? (
        <button type="button" className="cc-git-history__more" onClick={() => setLimit(limit + PAGE)}>
          加载更早的提交
        </button>
      ) : null}
    </div>
  )
}

/** CommitFiles 列出这次提交改动的文件，一行一个；点一行就选中它。 */
function CommitFiles(props: {
  space: string
  repo?: string
  commit: string
  selectedFile: string
  onSelectFile: (path: string) => void
}): JSX.Element {
  const { space, repo, commit, selectedFile, onSelectFile } = props
  const call = useCall()
  const detail = useGitData(
    () => call('gitview.commit', { space, repo, commit }),
    [space, repo ?? '', commit].join('|'),
  )

  if (detail.error) return <p className="cc-git-history__files-error">{detail.error.message}</p>
  if (!detail.data) return <p className="cc-git-history__files-loading">正在读取文件清单…</p>

  const files = detail.data.files
  return (
    <ul className="cc-git-history__files">
      {files.map(file => (
        <li key={file.path}>
          <button
            type="button"
            className={`cc-git-history__file${file.path === selectedFile ? ' cc-git-history__file--active' : ''}`}
            onClick={() => onSelectFile(file.path)}
            title={file.path}
          >
            <KindBadge change={file} />
            <FileEntryIcon name={file.path} kind="file" size={15} className="cc-git-history__file-icon" />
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
      ))}
    </ul>
  )
}

export type CommitDetailPanelProps = {
  space: string
  repo?: string
  target: string
  commit: string
  /** 只显示这一个文件；为空时只显示提交概要。 */
  file: string
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
}

/**
 * CommitDetailPanel 是右侧的详情：一次提交的概要，加上被选中的那一个文件的 diff。
 *
 * 只渲染被点中的文件：一次改上千个文件时，右侧永远只画一个，
 * 不会因为文件多而变慢，也不会出现一屏几十个 diff 看不清边界。
 */
export function CommitDetailPanel(props: CommitDetailPanelProps): JSX.Element {
  const {
    space,
    repo,
    target,
    commit,
    file,
    diffLayout,
    wordWrap,
    onChangeDiffLayout,
    onToggleWordWrap,
  } = props
  const call = useCall()
  const detail = useGitData(
    () => call('gitview.commit', { space, repo, commit }),
    [space, repo ?? '', commit].join('|'),
    commit !== '',
  )

  if (commit === '') return <p className="cc-muted">从左侧展开一条提交，再点其中的文件查看改动。</p>
  if (detail.error) return <ErrorBanner error={detail.error} onRetry={detail.refresh} />
  if (!detail.data) return <p className="cc-muted">正在读取提交详情…</p>

  const d = detail.data
  const chosen = d.files.find(item => item.path === file)
  return (
    <article className="cc-git-commit-detail">
      <CommitBrief detail={d} />
      <div className="cc-git-commit-detail__files">
        {chosen ? (
          <SingleFileDiff
            space={space}
            repo={repo}
            target={target}
            commit={d.id}
            change={chosen}
            diffLayout={diffLayout}
            wordWrap={wordWrap}
            onChangeDiffLayout={onChangeDiffLayout}
            onToggleWordWrap={onToggleWordWrap}
          />
        ) : (
          <p className="cc-muted">左侧选一个文件，这里显示它的改动。</p>
        )}
      </div>
    </article>
  )
}

/** SingleFileDiff 取一个文件的内容并渲染它的 diff。 */
function SingleFileDiff(props: {
  space: string
  repo?: string
  target: string
  commit: string
  change: GitFileChange
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
}): JSX.Element {
  const {
    space,
    repo,
    target,
    commit,
    change,
    diffLayout,
    wordWrap,
    onChangeDiffLayout,
    onToggleWordWrap,
  } = props
  // 只有这一个文件：取内容与渲染都只针对它。
  const files = React.useMemo(() => [change], [change])
  const contents = useFileContents(space, repo, 'commit', target, commit, files)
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

/**
 * CommitBrief 是提交信息条：默认只占一行，点一下展开完整说明与元信息。
 *
 * 提交说明经常有好几段，平铺出来会把下面的 diff 挤得只剩半屏。
 * 收成一条之后，默认看到的是「提交号、摘要、作者、时间、改动规模」这几项关键信息，
 * 想细读再展开。
 */
function CommitBrief(props: { detail: GitCommitDetail }): JSX.Element {
  const { detail } = props
  const [open, setOpen] = React.useState(false)
  const body = bodyText(detail.message)
  const title = firstLine(detail.message) || '（无提交说明）'

  return (
    <header className={`cc-git-brief${open ? ' cc-git-brief--open' : ''}`}>
      <button
        type="button"
        className="cc-git-brief__bar"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        title={open ? '收起提交说明' : '展开完整提交说明'}
      >
        <span className="cc-git-brief__caret" aria-hidden="true">
          {open ? '▾' : '▸'}
        </span>
        <span className="cc-git-brief__summary">{title}</span>
        <span className="cc-git-brief__meta">
          <Mono>{detail.id.slice(0, 7)}</Mono>
          <span>{detail.author}</span>
          <span>{formatCommitTime(detail.time)}</span>
          <span>
            {detail.files.length} 个文件
            <span className="cc-git-file__add"> +{sum(detail.files, 'added')}</span>
            <span className="cc-git-file__del"> −{sum(detail.files, 'removed')}</span>
          </span>
        </span>
      </button>
      {open ? (
        <div className="cc-git-brief__more">
          <div className="cc-git-commit-detail__meta">
            <Mono>{detail.id}</Mono>
            <span>{detail.author}</span>
            <span>{detail.email}</span>
            <span>{formatCommitTime(detail.time)}</span>
            {detail.parents.length > 1 ? <span>合并 · {detail.parents.length} 个父提交</span> : null}
          </div>
          {body ? <pre className="cc-git-commit-detail__body">{body}</pre> : null}
        </div>
      ) : null}
    </header>
  )
}

function firstLine(message: string): string {
  const line = message.split('\n', 1)[0] ?? ''
  return line.trim()
}

function bodyText(message: string): string {
  const index = message.indexOf('\n')
  if (index < 0) return ''
  return message.slice(index + 1).trim()
}

function sum(files: GitCommitDetail['files'], field: 'added' | 'removed'): number {
  return files.reduce((total, file) => total + (file.stats ? file.stats[field] : 0), 0)
}
