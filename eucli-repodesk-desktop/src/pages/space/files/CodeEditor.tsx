import * as React from 'react'
import { useThemeMode } from '../../../theme/ThemeStyle.tsx'
import { HighlightedLineText, useCodeHighlight } from './codeHighlightStore.tsx'
import { insertIndentAtSelection } from './fileEditorModel.ts'

export type CodeEditorProps = {
  value: string
  filePath: string
  wordWrap: boolean
  disabled?: boolean
  onChange: (nextValue: string) => void
  onSave: () => void
}

/**
 * CodeEditor 是带 Shiki 实时语法高亮的轻量等宽代码编辑区：
 * - 自动折行开启时：等宽镜像层直接承载彩色语法 token，上方透明编辑框仅显示光标与选区，实现行号、折行与语法色像素级重合；
 * - 关闭自动折行时：编辑框下方铺设滚动同步的彩色语法衬底层，同样支持 Tab 缩进与 Ctrl/Cmd+S 保存。
 */
export function CodeEditor(props: CodeEditorProps): JSX.Element {
  const { value, filePath, wordWrap, disabled = false, onChange, onSave } = props
  const themeMode = useThemeMode()
  const gutterRef = React.useRef<HTMLDivElement | null>(null)
  const backdropRef = React.useRef<HTMLDivElement | null>(null)

  const lines = React.useMemo(() => value.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n'), [value])
  const { lang, lines: highlightedLines } = useCodeHighlight(value, filePath, themeMode)
  const hasHighlight = highlightedLines !== null
  const lineCount = Math.max(1, lines.length)
  const lineNumbers = React.useMemo(() => {
    if (wordWrap) return ''
    const out = new Array<string>(lineCount)
    for (let i = 0; i < lineCount; i += 1) {
      out[i] = String(i + 1)
    }
    return out.join('\n')
  }, [lineCount, wordWrap])

  const handleScroll = (event: React.UIEvent<HTMLTextAreaElement>): void => {
    const { scrollTop, scrollLeft } = event.currentTarget
    if (gutterRef.current) gutterRef.current.scrollTop = scrollTop
    if (backdropRef.current) {
      backdropRef.current.scrollTop = scrollTop
      backdropRef.current.scrollLeft = scrollLeft
    }
  }

  const handleKeyDown = (event: React.KeyboardEvent<HTMLTextAreaElement>): void => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
      event.preventDefault()
      event.stopPropagation()
      onSave()
      return
    }
    if (event.key === 'Tab' && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault()
      const el = event.currentTarget
      const { value: nextValue, cursor } = insertIndentAtSelection(
        el.value,
        el.selectionStart,
        el.selectionEnd,
      )
      onChange(nextValue)
      requestAnimationFrame(() => {
        el.setSelectionRange(cursor, cursor)
      })
    }
  }

  const highlightClass = hasHighlight ? ' cc-files-editor--highlighted' : ''

  if (wordWrap) {
    const digits = Math.max(3, String(lineCount).length)
    const stageStyle = {
      '--cc-editor-gutter-w': `max(54px, calc(${digits}ch + 24px))`,
    } as React.CSSProperties
    return (
      <div
        className={`cc-files-code cc-files-editor cc-files-editor--wrap${highlightClass}`}
        role="region"
        aria-label="文件编辑器"
        data-word-wrap="true"
        data-highlight-lang={lang}
        data-highlighted={hasHighlight ? 'true' : 'false'}
      >
        <div className="cc-files-editor__stage" style={stageStyle}>
          <div className="cc-files-editor__mirror" aria-hidden="true">
            {lines.map((line, idx) => (
              <div className="cc-files-editor__mirror-row" key={idx}>
                <span className="cc-files-editor__mirror-num">{idx + 1}</span>
                <span className="cc-files-editor__mirror-text">
                  <HighlightedLineText tokens={highlightedLines?.[idx]} fallback={line} />
                </span>
              </div>
            ))}
          </div>
          <textarea
            className="cc-files-editor__input cc-files-editor__input--wrap"
            aria-label="编辑文件内容"
            value={value}
            disabled={disabled}
            spellCheck={false}
            autoCapitalize="off"
            autoComplete="off"
            autoCorrect="off"
            wrap="soft"
            onChange={event => onChange(event.target.value)}
            onKeyDown={handleKeyDown}
          />
        </div>
      </div>
    )
  }

  return (
    <div
      className={`cc-files-code cc-files-editor${highlightClass}`}
      role="region"
      aria-label="文件编辑器"
      data-word-wrap="false"
      data-highlight-lang={lang}
      data-highlighted={hasHighlight ? 'true' : 'false'}
    >
      <div className="cc-files-editor__gutter" ref={gutterRef} aria-hidden="true">
        {lineNumbers}
      </div>
      <div className="cc-files-editor__scroll-pane">
        {hasHighlight ? (
          <div className="cc-files-editor__backdrop" ref={backdropRef} aria-hidden="true">
            {lines.map((line, idx) => (
              <div className="cc-files-editor__backdrop-line" key={idx}>
                <HighlightedLineText tokens={highlightedLines[idx]} fallback={line} />
              </div>
            ))}
          </div>
        ) : null}
        <textarea
          className="cc-files-editor__input"
          aria-label="编辑文件内容"
          value={value}
          disabled={disabled}
          spellCheck={false}
          autoCapitalize="off"
          autoComplete="off"
          autoCorrect="off"
          wrap="off"
          onChange={event => onChange(event.target.value)}
          onScroll={handleScroll}
          onKeyDown={handleKeyDown}
        />
      </div>
    </div>
  )
}
