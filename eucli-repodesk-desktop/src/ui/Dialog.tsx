import * as React from 'react'

export type DialogProps = {
  title: string
  children: React.ReactNode
  footer?: React.ReactNode
  size?: 'default' | 'wide'
  onClose: () => void
}

/** Dialog 是模态框：按 Esc 或点遮罩关闭，打开时第一个输入框自动聚焦。 */
export function Dialog(props: DialogProps): JSX.Element {
  const { title, children, footer, size = 'default', onClose } = props
  const bodyRef = React.useRef<HTMLDivElement | null>(null)

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  React.useEffect(() => {
    const first = bodyRef.current?.querySelector<HTMLElement>(
      'input, textarea, select, button, [tabindex]:not([tabindex="-1"])',
    )
    first?.focus()
  }, [])

  return (
    <div className="cc-dialog-overlay" onClick={onClose}>
      <div
        className={size === 'wide' ? 'cc-dialog cc-dialog--wide' : 'cc-dialog'}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={event => event.stopPropagation()}
      >
        <header className="cc-dialog__header">
          <strong className="cc-dialog__title">{title}</strong>
        </header>
        <div className="cc-dialog__body" ref={bodyRef}>
          {children}
        </div>
        {footer ? <footer className="cc-dialog__footer">{footer}</footer> : null}
      </div>
    </div>
  )
}
