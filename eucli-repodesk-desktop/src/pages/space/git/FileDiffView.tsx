import * as React from 'react'
import { useCall } from '../../../backend/BackendProvider.tsx'
import type { GitFileChange } from '../../../api/types.ts'
import { toBackendError } from '../../../backend/errors.ts'
import type { BackendError } from '../../../backend/errors.ts'
import { Badge } from '../../../ui/Badge.tsx'
import { areFileEntriesEqual } from './diffItems.ts'

export type { FilePairFiles } from './filePair.ts'
export { filePairOf, formatCommitTime } from './filePair.ts'

/** 要看的是哪一种改动：某次提交、已暂存或未暂存。 */
export type DiffSide = 'commit' | 'staged' | 'unstaged'

/** 一个文件对应的内容；error 非空时表示这个文件取失败。 */
export type FileEntry = {
  before?: import('../../../api/types.ts').GitContent
  after?: import('../../../api/types.ts').GitContent
  error?: string
}

export type FileContents = {
  entries: Map<string, FileEntry>
  error: BackendError | undefined
  loading: boolean
}

/** fileKey 是文件在内容表里的键：内容按路径存放，旧路径只用于显示与取内容。 */
export function fileKey(change: GitFileChange): string {
  return change.path
}

/**
 * 一批里带多少个文件。
 *
 * 实测：一次请求有固定开销，批越大摊得越薄——40 个要 350ms，400 个只要 194ms。
 * 但太大又会让单次响应变得沉重，所以取服务端允许的上限附近。
 */
const BATCH_SIZE = 200

/**
 * useFileContents 一次取走一组文件的内容。
 *
 * 逐个文件发请求时，每个都要穿过控制台后台、服务器再到子进程，
 * 一个提交改几十个文件就排成长队，界面看起来像卡死。这里按批取，往返次数降到个位数。
 * 某一批失败只影响那一批，其余照常显示。
 */
export function useFileContents(
  space: string,
  repo: string | undefined,
  kind: DiffSide,
  target: string,
  commit: string,
  changes: GitFileChange[],
  refreshKey: string | number = '',
): FileContents {
  const call = useCall()
  const [state, setState] = React.useState<FileContents>({ entries: new Map(), error: undefined, loading: true })
  const scopeKey = [space, repo ?? '', kind, target, commit, changes.map(fileKey).join('|')].join('\u0000')
  const key = `${scopeKey}\u0000${String(refreshKey)}`
  const lastScopeRef = React.useRef<string | null>(null)

  React.useEffect(() => {
    let cancelled = false
    const sameScope = lastScopeRef.current === scopeKey
    lastScopeRef.current = scopeKey
    if (!sameScope) {
      setState({ entries: new Map(), error: undefined, loading: true })
    }
    void (async () => {
      const entries = new Map<string, FileEntry>()
      // 分批并发送出，不是一批等一批：串行时每批都要付一次固定开销，
      // 上千个文件就是十几秒。并发送出后总耗时接近最慢的那一批。
      const slices: GitFileChange[][] = []
      for (let start = 0; start < changes.length; start += BATCH_SIZE) {
        slices.push(changes.slice(start, start + BATCH_SIZE))
      }
      try {
        await Promise.all(
          slices.map(async slice => {
            const result = await call('gitview.files', {
              space,
              repo,
              side: kind,
              target: kind === 'commit' ? undefined : target,
              commit: kind === 'commit' ? commit : undefined,
              items: slice.map(change => ({ path: change.path, oldPath: change.oldPath })),
            })
            if (cancelled) return
            for (const file of result.files) {
              entries.set(file.path, {
                before: file.before,
                after: file.after,
                error: file.error,
              })
            }
            // 多批时哪个先回来就先显示哪一批，不必等全部到齐；单批原地刷新时直接由收尾统一比较提交。
            if (slices.length > 1) {
              setState({ entries: new Map(entries), error: undefined, loading: true })
            }
          }),
        )
        if (!cancelled) {
          setState(prev => {
            const unchanged = sameScope && areFileEntriesEqual(prev.entries, entries)
            if (unchanged && !prev.loading && prev.error === undefined) return prev
            return { entries: unchanged ? prev.entries : entries, error: undefined, loading: false }
          })
        }
      } catch (failure) {
        if (!cancelled) setState({ entries, error: toBackendError(failure), loading: false })
      }
    })()
    return () => {
      cancelled = true
    }
    // changes 与 scopeKey 已编码进 key，这里仅按 key 变化重取。
  }, [key])

  return state
}

/** DiffPlaceholder 是文件的标题行加一句说明：读取中、二进制、过大或出错时用它占位。 */
export function DiffPlaceholder(props: { change: GitFileChange; note: string }): JSX.Element {
  const { change, note } = props
  return (
    <div className="cc-git-diff">
      <FileRow change={change} />
      <p className="cc-git-diff__note">{note}</p>
    </div>
  )
}

/** FileRow 是文件标题行：改动种类、路径与增删行数。 */
export function FileRow(props: { change: GitFileChange; trailing?: React.ReactNode }): JSX.Element {
  const { change, trailing } = props
  return (
    <div className="cc-git-file">
      <Badge tone={kindTone(change.kind)}>{kindLabel(change.kind)}</Badge>
      <span className="cc-git-file__path" title={change.path}>
        {change.oldPath ? `${change.oldPath} → ${change.path}` : change.path}
      </span>
      <span className="cc-git-file__stats">
        {change.stats ? (
          <>
            <span className="cc-git-file__add">+{change.stats.added}</span>
            <span className="cc-git-file__del">−{change.stats.removed}</span>
          </>
        ) : (
          <span className="cc-muted">{change.binary ? '二进制' : '—'}</span>
        )}
      </span>
      {trailing}
    </div>
  )
}

function kindLabel(kind: GitFileChange['kind']): string {
  switch (kind) {
    case 'added':
      return '新增'
    case 'deleted':
      return '删除'
    case 'renamed':
      return '改名'
    case 'copied':
      return '复制'
    case 'typeChanged':
      return '类型变化'
    case 'conflicted':
      return '冲突'
    default:
      return '修改'
  }
}

function kindTone(kind: GitFileChange['kind']): 'ok' | 'bad' | 'warn' | 'neutral' {
  switch (kind) {
    case 'added':
      return 'ok'
    case 'deleted':
      return 'bad'
    case 'conflicted':
      return 'warn'
    default:
      return 'neutral'
  }
}
