import * as React from 'react'
import { insertIndentAtSelection } from './fileEditorModel.ts'

export type CodeEditorProps = {
  value: string
  disabled?: boolean
  onChange: (nextValue: string) => void
  onSave: () => void
}

/**
 * CodeEditor 是轻量等宽代码编辑区：
 * - 与只读代码视图共享等宽排版与左侧行号槽，行高锁定整数像素保证长文件行号零漂移；
 * - 支持 Tab 插入缩进、Ctrl/Cmd+S 保存，以及滚动事件同步行号槽（零额外副作用钩子）。
 */
export function CodeEditor(props: CodeEditorProps): JSX.Element {
  const { value, disabled = false, onChange, onSave } = props
  const gutterRef = React.useRef<HTMLDivElement | null>(null)
  const lineCount = Math.max(1, value.split('\n').length)
  const lineNumbers = React.useMemo(() => {
    const out = new Array<string>(lineCount)
    for (let i = 0; i < lineCount; i += 1) {
      out[i] = String(i + 1)
    }
    return out.join('\n')
  }, [lineCount])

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

  return (
    <div className="cc-files-code cc-files-editor" role="region" aria-label="文件编辑器">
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
