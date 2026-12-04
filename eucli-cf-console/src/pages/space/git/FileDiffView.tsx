import * as React from 'react'
import { useCall } from '../../../backend/BackendProvider.tsx'
import type { GitFileChange, GitFilePair } from '../../../api/types.ts'
import { toBackendError } from '../../../backend/errors.ts'
import type { BackendError } from '../../../backend/errors.ts'
import { Badge } from '../../../ui/Badge.tsx'
import { filePairOf } from './filePair.ts'

export type { FilePairFiles } from './filePair.ts'
export { filePairOf, formatCommitTime } from './filePair.ts'

/** 要看的是哪一种改动：某次提交、已暂存或未暂存。 */
export type DiffSide = 'commit' | 'staged' | 'unstaged'

export type FilePairState = {
  data: GitFilePair | undefined
  error: BackendError | undefined
  loading: boolean
}

/**
 * useFilePair 取一个文件改动前后的两份内容。
 *
 * 每次切换文件都重新读取：暂存区与工作区的内容随时可能变，缓存反而会显示旧内容。
 */
export function useFilePair(
  space: string,
  kind: DiffSide,
  target: string,
  commit: string,
  change: GitFileChange,
): FilePairState {
  const call = useCall()
  const [state, setState] = React.useState<FilePairState>({ data: undefined, error: undefined, loading: true })
  const key = [space, kind, target, commit, change.oldPath ?? '', change.path].join('\u0000')

  React.useEffect(() => {
    let cancelled = false
    setState({ data: undefined, error: undefined, loading: true })
    void (async () => {
      try {
        const data = await call('gitview.file', {
          space,
          side: kind,
          target: kind === 'commit' ? undefined : target,
          commit: kind === 'commit' ? commit : undefined,
          path: change.path,
          oldPath: change.oldPath,
        })
        if (!cancelled) setState({ data, error: undefined, loading: false })
      } catch (failure) {
        if (!cancelled) setState({ data: undefined, error: toBackendError(failure), loading: false })
      }
    })()
    return () => {
      cancelled = true
    }
  }, [call, key, space])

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

