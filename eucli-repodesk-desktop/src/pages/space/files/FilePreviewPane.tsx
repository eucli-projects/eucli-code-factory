import type { FilePreview } from '../../../api/types.ts'
import type { BackendError } from '../../../backend/errors.ts'
import { shortCommit } from '../../../format.ts'
import { useThemeMode } from '../../../theme/ThemeStyle.tsx'
import { Badge } from '../../../ui/Badge.tsx'
import { Button } from '../../../ui/Button.tsx'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { Loading } from '../../../ui/Loading.tsx'
import { Mono } from '../../../ui/Mono.tsx'
import { CodeEditor } from './CodeEditor.tsx'
import { HighlightedLineText, useCodeHighlight } from './codeHighlightStore.tsx'
import { FileEntryIcon } from './FileEntryIcon.tsx'
import { formatBytes, splitTextLines } from './fileTreeModel.ts'

export type FilePreviewPaneProps = {
  selectedPath: string
  preview: FilePreview | undefined
  loading: boolean
  error: BackendError | undefined
  editable: boolean
  editorText: string
  isDirty: boolean
  diskChanged: boolean
  saving: boolean
  wordWrap: boolean
  onToggleWordWrap: (wrap: boolean) => void
  onRetry: () => void
  onCopy: (text: string, label: string) => void
  onDraftChange: (nextText: string) => void
  onSave: () => void
  onDiscard: () => void
}

function resolvePlaceholder(props: {
  selectedPath: string
  preview: FilePreview | undefined
  loading: boolean
  error: BackendError | undefined
  isDirty: boolean
  onRetry: () => void
}): JSX.Element | null {
  const { selectedPath, preview, loading, error, isDirty, onRetry } = props
  if (!selectedPath) {
    return (
      <EmptyState
        title="选择一个文件以查看或编辑"
        detail="从左侧目录树点选磁盘文本文件即可直接编辑并按 Ctrl+S 保存；Git 快照与非文本文件保持只读。"
      />
    )
  }
  if (isDirty) return null
  if (error) return <ErrorBanner error={error} onRetry={onRetry} />
  if (loading && (!preview || preview.path !== selectedPath)) {
    return <Loading text="正在读取文件内容…" />
  }
  if (!preview) {
    return <EmptyState title="暂无预览内容" detail="请重新选择文件或刷新目录树。" />
  }
  return null
}

/** FilePreviewPane 是右侧文件面板：磁盘实时文本文件可直接编辑并 Ctrl+S 保存，其余类型严格只读。 */
export function FilePreviewPane(props: FilePreviewPaneProps): JSX.Element {
  const {
    selectedPath,
    preview,
    loading,
    error,
    editable,
    editorText,
    isDirty,
    diskChanged,
    saving,
    wordWrap,
    onToggleWordWrap,
    onRetry,
    onCopy,
    onDraftChange,
    onSave,
    onDiscard,
  } = props

  const placeholder = resolvePlaceholder({ selectedPath, preview, loading, error, isDirty, onRetry })
  if (placeholder) {
    return <div className="cc-files-preview cc-files-preview--empty">{placeholder}</div>
  }

  const displayPath = preview?.path ?? selectedPath
  const fileName = displayPath.split('/').pop() ?? displayPath
  const showEditor = editable || isDirty
  const isReadOnlyText = preview?.entryKind === 'file' && preview.content.kind === 'text'
  const isText = showEditor || isReadOnlyText
  const textValue = showEditor ? editorText : (preview?.content.text ?? '')
  const lines = isText ? splitTextLines(textValue) : []

  return (
    <article className="cc-files-preview">
      <header className="cc-files-preview__head">
        <div className="cc-inline cc-files-preview__title-row">
          <FileEntryIcon name={fileName} kind="file" size={18} className="cc-files-preview__icon" />
          <h2 className="cc-files-preview__name" title={displayPath}>
            {fileName}
          </h2>
          <PreviewBadges preview={preview} isDirty={isDirty} diskChanged={diskChanged} />
          <PreviewStats
            size={preview?.size}
            lineCount={isText ? lines.length : undefined}
            showShortcut={showEditor}
          />
        </div>
        <PreviewActions
          path={displayPath}
          isText={isText}
          textValue={textValue}
          isDirty={isDirty}
          diskChanged={diskChanged}
          saving={saving}
          wordWrap={wordWrap}
          onToggleWordWrap={onToggleWordWrap}
          onCopy={onCopy}
          onSave={onSave}
          onDiscard={onDiscard}
        />
      </header>
      <div className="cc-files-preview__body">
        {showEditor ? (
          <CodeEditor
            value={editorText}
            filePath={displayPath}
            wordWrap={wordWrap}
            disabled={saving}
            onChange={onDraftChange}
            onSave={onSave}
          />
        ) : preview ? (
          <ReadOnlyPreviewBody
            preview={preview}
            filePath={displayPath}
            lines={lines}
            wordWrap={wordWrap}
            onCopy={onCopy}
          />
        ) : null}
      </div>
    </article>
  )
}

function PreviewStats(props: {
  size: number | undefined
  lineCount: number | undefined
  showShortcut: boolean
}): JSX.Element | null {
  const { size, lineCount, showShortcut } = props
  if (size === undefined && lineCount === undefined && !showShortcut) return null
  return (
    <span className="cc-files-preview__stats">
      {size !== undefined ? <span>{formatBytes(size)}</span> : null}
      {lineCount !== undefined ? <span>{lineCount} 行</span> : null}
      {showShortcut ? <span className="cc-files-preview__shortcut">Ctrl+S 保存</span> : null}
    </span>
  )
}

function PreviewBadges(props: {
  preview: FilePreview | undefined
  isDirty: boolean
  diskChanged: boolean
}): JSX.Element {
  const { preview, isDirty, diskChanged } = props
  return (
    <>
      {preview ? (
        <Badge tone={preview.source === 'disk' ? 'ok' : 'neutral'}>
          {preview.source === 'disk' ? '磁盘实时' : `Git 快照 · ${shortCommit(preview.commit)}`}
        </Badge>
      ) : null}
      {isDirty ? <Badge tone="warn">未保存</Badge> : null}
      {isDirty && diskChanged ? <Badge tone="bad">磁盘已有外部改动</Badge> : null}
    </>
  )
}

function PreviewActions(props: {
  path: string
  isText: boolean
  textValue: string
  isDirty: boolean
  diskChanged: boolean
  saving: boolean
  wordWrap: boolean
  onToggleWordWrap: (wrap: boolean) => void
  onCopy: (text: string, label: string) => void
  onSave: () => void
  onDiscard: () => void
}): JSX.Element {
  const {
    path,
    isText,
    textValue,
    isDirty,
    diskChanged,
    saving,
    wordWrap,
    onToggleWordWrap,
    onCopy,
    onSave,
    onDiscard,
  } = props
  return (
    <div className="cc-files-preview__actions">
      {isDirty ? (
        <>
          <Button variant="secondary" onClick={onDiscard} disabled={saving}>
            撤销修改
          </Button>
          <Button variant="primary" onClick={onSave} disabled={saving}>
            {saving ? '正在保存…' : diskChanged ? '保存并对比' : '保存'}
          </Button>
        </>
      ) : null}
      {isText ? (
        <button
          type="button"
          className={`cc-wrap-toggle${wordWrap ? ' cc-wrap-toggle--active' : ''}`}
          aria-pressed={wordWrap}
          title={wordWrap ? '当前已开启自动折行（保持原行号），点击关闭' : '点击开启自动折行（保持原行号）'}
          onClick={() => onToggleWordWrap(!wordWrap)}
        >
          自动折行
        </button>
      ) : null}
      <Button variant="secondary" onClick={() => onCopy(path, '路径')}>
        复制路径
      </Button>
      {isText ? (
        <Button variant="secondary" onClick={() => onCopy(textValue, '内容')}>
          复制内容
        </Button>
      ) : null}
    </div>
  )
}

function ReadOnlyPreviewBody(props: {
  preview: FilePreview
  filePath: string
  lines: string[]
  wordWrap: boolean
  onCopy: (text: string, label: string) => void
}): JSX.Element {
  const { preview, filePath, lines, wordWrap, onCopy } = props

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
          detail={`文件大小 ${formatBytes(preview.content.size ?? preview.size)}，暂不支持文本预览与编辑。`}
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
      return <CodeViewer lines={lines} filePath={filePath} wordWrap={wordWrap} />
  }
}

function CodeViewer(props: { lines: string[]; filePath: string; wordWrap: boolean }): JSX.Element {
  const { lines, filePath, wordWrap } = props
  const themeMode = useThemeMode()
  const joined = lines.join('\n')
  const { lang, lines: highlightedLines } = useCodeHighlight(joined, filePath, themeMode)

  return (
    <div
      className="cc-files-code"
      role="region"
      aria-label="文件内容"
      data-word-wrap={wordWrap ? 'true' : 'false'}
      data-highlight-lang={lang}
      data-highlighted={highlightedLines ? 'true' : 'false'}
    >
      <table className={`cc-files-code__table${wordWrap ? ' cc-files-code__table--wrap' : ''}`}>
        <tbody>
          {lines.map((line, idx) => (
            <tr key={idx}>
              <td className="cc-files-code__gutter" aria-hidden="true">
                {idx + 1}
              </td>
              <td className="cc-files-code__line">
                <HighlightedLineText tokens={highlightedLines?.[idx]} fallback={line} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
