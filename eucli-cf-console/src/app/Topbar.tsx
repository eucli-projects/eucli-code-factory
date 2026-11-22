import * as React from 'react'
import { ConnectionPill } from './ConnectionPill.tsx'

type WindowControlActions = {
  minimize: () => Promise<void> | void
  toggleMaximize: () => Promise<void> | void
  closeToTray: () => Promise<void> | void
}

export type TopbarProps = {
  location: string
  standalone: boolean
  onStartDragging: () => Promise<void> | void
  onOpenConnection: () => void
  windowActions: WindowControlActions
}

function run(action: () => Promise<void> | void) {
  Promise.resolve(action()).catch(() => {})
}

function WindowControls({ actions }: { actions: WindowControlActions }): JSX.Element {
  return (
    <div className="cc-topbar__window-controls" data-window-controls="true" aria-label="窗口控制">
      <button type="button" aria-label="最小化" onClick={() => run(actions.minimize)}>
        <span aria-hidden="true">-</span>
      </button>
      <button type="button" aria-label="最大化或还原" onClick={() => run(actions.toggleMaximize)}>
        <span aria-hidden="true">□</span>
      </button>
      <button type="button" className="cc-topbar__close" aria-label="关闭到托盘" onClick={() => run(actions.closeToTray)}>
        <span aria-hidden="true">×</span>
      </button>
    </div>
  )
}

/** Topbar 是自绘顶栏：空白处按下左键可拖动窗口。 */
export function Topbar(props: TopbarProps): JSX.Element {
  const { location, standalone, onStartDragging, onOpenConnection, windowActions } = props

  const onPointerDown = React.useCallback((event: React.PointerEvent<HTMLElement>) => {
    if (event.button !== 0) return
    const target = event.target as HTMLElement | null
    if (target?.closest('button, a, input, textarea, select, [role="button"], [data-window-controls="true"]')) return
    run(onStartDragging)
  }, [onStartDragging])

  return (
    <header className="cc-topbar" onPointerDown={onPointerDown}>
      <span className="cc-topbar__app">eucli-code-factory-console</span>
      <span className="cc-topbar__sep" aria-hidden="true">/</span>
      <span className="cc-topbar__location" aria-live="polite">{location}</span>
      <div className="cc-topbar__spacer" />
      <ConnectionPill onOpen={onOpenConnection} />
      {standalone ? <WindowControls actions={windowActions} /> : null}
    </header>
  )
}
