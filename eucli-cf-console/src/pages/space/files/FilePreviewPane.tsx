import * as React from 'react'
import type { FilePreview } from '../../../api/types.ts'
import type { BackendError } from '../../../backend/errors.ts'
import { shortCommit } from '../../../format.ts'
import { Badge } from '../../../ui/Badge.tsx'
import { Button } from '../../../ui/Button.tsx'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { Loading } from '../../../ui/Loading.tsx'
import { Mono } from '../../../ui/Mono.tsx'
import { formatBytes, splitTextLines } from './fileTreeModel.ts'

export type FilePreviewPaneProps = {
  selectedPath: string
  preview: FilePreview | undefined
  loading: boolean
  error: BackendError | undefined
  onRetry: () => void
  onCopy: (text: string, label: string) => void
}

/** FilePreviewPane 是右侧只读文件内容预览面板，支持复制路径与复制文本正文。 */
export function FilePreviewPane(props: FilePreviewPaneProps): JSX.Element {
  const { selectedPath, preview, loading, error, onRetry, onCopy } = props

  if (!selectedPath) {
    return (
      <div className="cc-files-preview cc-files-preview--empty">
        <EmptyState title="选择一个文件以预览内容" detail="从左侧目录树展开文件夹并点选任意文件，全部操作严格只读。" />
      </div>
    )
  }

  if (error) {
    return (
      <div className="cc-files-preview cc-files-preview--empty">
        <ErrorBanner error={error} onRetry={onRetry} />
      </div>
    )
  }

  if (loading && (!preview || preview.path !== selectedPath)) {
    return (
      <div className="cc-files-preview cc-files-preview--empty">
        <Loading text="正在读取文件内容…" />
      </div>
    )
  }

  if (!preview) {
    return (
      <div className="cc-files-preview cc-files-preview--empty">
        <EmptyState title="暂无预览内容" detail="请重新选择文件或刷新目录树。" />
      </div>
    )
  }

  const isText = preview.entryKind === 'file' && preview.content.kind === 'text'
  const textValue = isText ? (preview.content.text ?? '') : ''
  const lines = isText ? splitTextLines(textValue) : []
  const fileName = preview.path.split('/').pop() ?? preview.path

  return (
    <article className="cc-files-preview">
      <header className="cc-files-preview__head">
        <div className="cc-files-preview__title-group">
          <div className="cc-inline">
            <h2 className="cc-files-preview__name">{fileName}</h2>
            <Badge tone={preview.source === 'disk' ? 'ok' : 'neutral'}>
              {preview.source === 'disk' ? '磁盘实时' : `Git 快照 · ${shortCommit(preview.commit)}`}
            </Badge>
          </div>
          <div className="cc-files-preview__meta">
            <Mono>{preview.path}</Mono>
            {preview.size !== undefined ? <span>{formatBytes(preview.size)}</span> : null}
            {isText ? <span>{lines.length} 行</span> : null}
          </div>
        </div>
        <div className="cc-files-preview__actions">
          <Button variant="secondary" onClick={() => onCopy(preview.path, '路径')}>
            复制路径
          </Button>
          {isText ? (
            <Button variant="secondary" onClick={() => onCopy(textValue, '内容')}>
              复制内容
            </Button>
          ) : null}
        </div>
      </header>
      <div className="cc-files-preview__body">
        <PreviewBody preview={preview} lines={lines} onCopy={onCopy} />
      </div>
    </article>
  )
}

function PreviewBody(props: {
  preview: FilePreview
  lines: string[]
  onCopy: (text: string, label: string) => void
}): JSX.Element {
  const { preview, lines, onCopy } = props

  if (preview.entryKind === 'missing') {
    return <EmptyState title="文件已不存在" detail="该路径在磁盘或当前提交中已不存在，请刷新目录树。" />
  }
  if (preview.entryKind === 'symlink') {
    const target = preview.linkTarget ?? ''
    return (
      <div className="cc-files-preview__notice">
        <EmptyState title="符号链接（只读元信息）" detail="出于安全隔离边界，不会自动跟随符号链接读取目标正文。" />
        <div className="cc-files-preview__kv">
          <span className="cc-muted">链接目标</span>
          <Mono>{target || '（空）'}</Mono>
          {target ? (
            <Button variant="secondary" onClick={() => onCopy(target, '链接目标')}>
              复制目标
            </Button>
          ) : null}
        </div>
      </div>
    )
  }
  if (preview.entryKind === 'submodule') {
    const sha = preview.submoduleCommit ?? ''
    return (
      <div className="cc-files-preview__notice">
        <EmptyState title="Git 子模块引用" detail="当前为未检出分支的 Git 快照，此处记录子模块绑定的提交号。" />
        <div className="cc-files-preview__kv">
          <span className="cc-muted">子模块提交</span>
          <Mono>{sha || '—'}</Mono>
          {sha ? (
            <Button variant="secondary" onClick={() => onCopy(sha, '子模块提交号')}>
              复制提交号
            </Button>
          ) : null}
        </div>
      </div>
    )
  }

  switch (preview.content.kind) {
    case 'binary':
      return (
        <EmptyState
          title="二进制文件"
          detail={`文件大小 ${formatBytes(preview.content.size ?? preview.size)}，暂不支持文本预览。`}
        />
      )
    case 'tooLarge':
      return (
        <EmptyState
          title="文件超过 2 MiB 预览上限"
          detail={`当前文件大小 ${formatBytes(preview.content.size ?? preview.size)}，为保持界面流畅不加载全文。`}
        />
      )
    case 'absent':
      return <EmptyState title="文件内容不可用" detail="该路径当前没有可展示的文本内容。" />
    case 'text':
      if (lines.length === 0) {
        return <EmptyState title="空文件" detail="0 字节，没有文本内容。" />
      }
      return <CodeViewer lines={lines} />
  }
}

function CodeViewer(props: { lines: string[] }): JSX.Element {
  const { lines } = props
  return (
    <div className="cc-files-code" role="region" aria-label="文件内容">
      <table className="cc-files-code__table">
        <tbody>
          {lines.map((line, idx) => (
            <tr key={idx}>
              <td className="cc-files-code__gutter" aria-hidden="true">
                {idx + 1}
              </td>
              <td className="cc-files-code__line">{line === '' ? '\u00A0' : line}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
