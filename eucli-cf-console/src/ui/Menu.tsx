import * as React from 'react'
import { useToast } from './Toast.tsx'

/**
 * MenuItem 是菜单中的一项。
 * disabled 为真时显示为禁用、不可点击；reason 作为悬停说明（通常写不可用的原因）。
 * onSelect 可以是异步的；抛出的错误统一交给提示条显示，不会被吞掉。
 */
export type MenuItem = {
  label: string
  onSelect: () => void | Promise<void>
  danger?: boolean
  disabled?: boolean
  reason?: string
}

/** Menu 是「⋯」按钮弹出的菜单；点外部关闭。 */
export function Menu(props: { items: MenuItem[]; label?: string }): JSX.Element {
  const { items, label = '更多操作' } = props
  const toast = useToast()
  const [open, setOpen] = React.useState(false)
  const rootRef = React.useRef<HTMLDivElement | null>(null)

  React.useEffect(() => {
    if (!open) return
    const onPointerDown = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onPointerDown, true)
    return () => document.removeEventListener('pointerdown', onPointerDown, true)
  }, [open])

  const select = (item: MenuItem) => {
    setOpen(false)
    Promise.resolve()
      .then(() => item.onSelect())
      .catch(error => toast.error(error, `${item.label}失败`))
  }

  return (
    <div className="cc-menu" ref={rootRef}>
      <button
        type="button"
        className="cc-menu__trigger"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(current => !current)}
      >
        ⋯
      </button>
      {open ? (
        <div className="cc-menu__list" role="menu">
          {items.map(item => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              className={`cc-menu__item${item.danger ? ' cc-menu__item--danger' : ''}`}
              disabled={item.disabled}
              aria-disabled={item.disabled}
              title={item.reason}
              onClick={() => select(item)}
            >
              {item.label}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  )
}
