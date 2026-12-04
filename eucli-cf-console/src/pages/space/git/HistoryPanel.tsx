import * as React from 'react'
import { useCall } from '../../../backend/BackendProvider.tsx'
import type { GitCommitDetail, GitFileChange } from '../../../api/types.ts'
import { useGitData } from '../../../hooks/useGitData.ts'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { Mono } from '../../../ui/Mono.tsx'
import { FileDiffList } from './DiffFile.tsx'
import { useFileContents } from './FileDiffView.tsx'
import { formatCommitTime } from './filePair.ts'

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

export type HistoryPanelProps = {
  space: string
  target: string
  version: number
  selected: string
  onSelect: (commit: string) => void
}

const PAGE = 60

/**
 * HistoryPanel 是分支的提交历史：新的在前，可继续加载更早的提交。
 *
 * 列表按拓扑顺序来自服务器，合并提交标注父提交数量；选中一条交给右侧的详情面板。
 */
export function HistoryPanel(props: HistoryPanelProps): JSX.Element {
  const { space, target, version, selected, onSelect } = props
  const call = useCall()
  const [limit, setLimit] = React.useState(PAGE)

  // 换目标时把已加载的页数收回去，避免把上一个分支的数量带过来。
  React.useEffect(() => {
    setLimit(PAGE)
  }, [space, target])

  const page = useGitData<CommitPage>(
    () => call('gitview.log', { space, target, limit }),
    [space, target, version, limit].join('|'),
  )

  if (page.error) return <ErrorBanner error={page.error} onRetry={page.refresh} />
  if (!page.data) return <p className="cc-muted">正在读取提交历史…</p>
  if (page.data.commits.length === 0) return <p className="cc-muted">这个分支还没有提交。</p>

  return (
    <div className="cc-git-history">
      <ul className="cc-git-history__list" role="listbox" aria-label="提交历史">
        {page.data.commits.map(commit => (
          <li key={commit.id}>
            <button
              type="button"
              role="option"
              aria-selected={commit.id === selected}
              className={`cc-git-history__item${commit.id === selected ? ' cc-git-history__item--active' : ''}`}
              onClick={() => onSelect(commit.id)}
              title={commit.id}
            >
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
          </li>
        ))}
      </ul>
      {page.data.hasMore ? (
        <button type="button" className="cc-git-history__more" onClick={() => setLimit(limit + PAGE)}>
          加载更早的提交
        </button>
      ) : null}
    </div>
  )
}

export type CommitDetailPanelProps = {
  space: string
  target: string
  commit: string
}

/** CommitDetailPanel 是一次提交的详情：说明与它改动的文件，逐个文件可展开看 diff。 */
export function CommitDetailPanel(props: CommitDetailPanelProps): JSX.Element {
  const { space, target, commit } = props
  const call = useCall()
  const detail = useGitData(
    () => call('gitview.commit', { space, commit }),
    [space, commit].join('|'),
    commit !== '',
  )

  if (commit === '') return <p className="cc-muted">从左侧选择一条提交查看改动。</p>
  if (detail.error) return <ErrorBanner error={detail.error} onRetry={detail.refresh} />
  if (!detail.data) return <p className="cc-muted">正在读取提交详情…</p>

  const d = detail.data
  return (
    <article className="cc-git-commit-detail">
      <header className="cc-git-commit-detail__head">
        <h2 className="cc-git-commit-detail__title">{firstLine(d.message) || '（无提交说明）'}</h2>
        <div className="cc-git-commit-detail__meta">
          <Mono>{d.id}</Mono>
          <span>{d.author}</span>
          <span>{d.email}</span>
          <span>{formatCommitTime(d.time)}</span>
          {d.parents.length > 1 ? <span>合并 · {d.parents.length} 个父提交</span> : null}
        </div>
        {bodyText(d.message) ? <pre className="cc-git-commit-detail__body">{bodyText(d.message)}</pre> : null}
        <div className="cc-git-commit-detail__stats">
          共 {d.files.length} 个文件，
          <span className="cc-git-file__add">+{sum(d.files, 'added')}</span>
          <span className="cc-git-file__del">−{sum(d.files, 'removed')}</span>
        </div>
      </header>
      <div className="cc-git-commit-detail__files">
        <CommitFiles space={space} target={target} commit={d.id} files={d.files} />
      </div>
    </article>
  )
}

/** CommitFiles 取这次提交涉及的全部文件内容并渲染；一次批量取齐，不逐个发请求。 */
function CommitFiles(props: {
  space: string
  target: string
  commit: string
  files: GitCommitDetail['files']
}): JSX.Element {
  const { space, target, commit, files } = props
  const contents = useFileContents(space, 'commit', target, commit, files)
  return <FileDiffList changes={files} contents={contents.entries} loading={contents.loading} />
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

function sum(files: GitFileChange[], field: 'added' | 'removed'): number {
  return files.reduce((total, file) => total + (file.stats ? file.stats[field] : 0), 0)
}
