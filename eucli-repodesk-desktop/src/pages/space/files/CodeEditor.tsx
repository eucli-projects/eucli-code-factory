import * as React from 'react'
import { insertIndentAtSelection } from './fileEditorModel.ts'

export type CodeEditorProps = {
  value: string
  wordWrap: boolean
  disabled?: boolean
  onChange: (nextValue: string) => void
  onSave: () => void
}

/**
 * CodeEditor 是轻量等宽代码编辑区：
 * - 自动折行开启时采用「等宽镜像行槽 + 透明覆层编辑框」同容器布局，无需 ResizeObserver 即可在任意窗口宽度下保持真实逻辑行号与软折行像素对齐；
 * - 关闭自动折行时退回单槽横向滚动，支持 Tab 插入缩进与 Ctrl/Cmd+S 保存。
 */
export function CodeEditor(props: CodeEditorProps): JSX.Element {
  const { value, wordWrap, disabled = false, onChange, onSave } = props
  const gutterRef = React.useRef<HTMLDivElement | null>(null)
  const lines = React.useMemo(() => value.split('\n'), [value])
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
    if (gutterRef.current) {
      gutterRef.current.scrollTop = event.currentTarget.scrollTop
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

  if (wordWrap) {
    const digits = Math.max(3, String(lineCount).length)
    const stageStyle = {
      '--cc-editor-gutter-w': `max(54px, calc(${digits}ch + 24px))`,
    } as React.CSSProperties
    return (
      <div
        className="cc-files-code cc-files-editor cc-files-editor--wrap"
        role="region"
        aria-label="文件编辑器"
        data-word-wrap="true"
      >
        <div className="cc-files-editor__stage" style={stageStyle}>
          <div className="cc-files-editor__mirror" aria-hidden="true">
            {lines.map((line, idx) => (
              <div className="cc-files-editor__mirror-row" key={idx}>
                <span className="cc-files-editor__mirror-num">{idx + 1}</span>
                <span className="cc-files-editor__mirror-text">
                  {line === '' ? '\u00A0' : line}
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
      className="cc-files-code cc-files-editor"
      role="region"
      aria-label="文件编辑器"
      data-word-wrap="false"
    >
      <div className="cc-files-editor__gutter" ref={gutterRef} aria-hidden="true">
        {lineNumbers}
      </div>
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
  )
}
