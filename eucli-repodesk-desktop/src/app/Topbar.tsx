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
  searchQuery: string
  searchDisabled?: boolean
  settingsActive: boolean
  homeDisabled?: boolean
  onGoHome: () => void
  onSearchChange: (value: string) => void
  onStartDragging: () => Promise<void> | void
  onOpenConnection: () => void
  onToggleSettings: () => void
  windowActions: WindowControlActions
}

function run(action: () => Promise<void> | void) {
  Promise.resolve(action()).catch(() => {})
}

function SettingsGearIcon(): JSX.Element {
  return (
    <svg
      className="cc-topbar__gear-icon"
      viewBox="0 0 24 24"
      width="16"
      height="16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.9"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="3.25" />
      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c0 .66.39 1.26 1 1.51.17.07.35.1.51.1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
    </svg>
  )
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

/** Topbar 是自绘顶栏：空白处按下左键可拖动窗口，正中常驻全局仓库搜索框，右侧放置连接状态与齿轮设置入口。 */
export function Topbar(props: TopbarProps): JSX.Element {
  const {
    location,
    standalone,
    searchQuery,
    searchDisabled,
    settingsActive,
    homeDisabled,
    onGoHome,
    onSearchChange,
    onStartDragging,
    onOpenConnection,
    onToggleSettings,
    windowActions,
  } = props

  const onPointerDown = React.useCallback((event: React.PointerEvent<HTMLElement>) => {
    if (event.button !== 0) return
    const target = event.target as HTMLElement | null
    if (target?.closest('button, a, input, textarea, select, [role="button"], [data-window-controls="true"]')) return
    run(onStartDragging)
  }, [onStartDragging])

  return (
    <header className="cc-topbar" onPointerDown={onPointerDown}>
      <div className="cc-topbar__left">
        <button
          type="button"
          className="cc-topbar__app"
          disabled={homeDisabled}
          title={homeDisabled ? '先完成连接设置' : '返回总览'}
          onClick={onGoHome}
        >
          eucli-repodesk
        </button>
        <span className="cc-topbar__sep" aria-hidden="true">/</span>
        <span className="cc-topbar__location" aria-live="polite">{location}</span>
      </div>
      <div className="cc-topbar__search">
        <input
          type="search"
          className="cc-topbar__search-input"
          aria-label="搜索仓库"
          placeholder="搜索仓库或路径…"
          value={searchQuery}
          disabled={searchDisabled}
          onChange={event => onSearchChange(event.target.value)}
          onKeyDown={event => {
            if (event.key === 'Escape' && searchQuery) {
              event.preventDefault()
              onSearchChange('')
            }
          }}
        />
        {searchQuery ? (
          <button
            type="button"
            className="cc-topbar__search-clear"
            aria-label="清空搜索"
            onClick={() => onSearchChange('')}
          >
            ×
          </button>
        ) : null}
      </div>
      <div className="cc-topbar__right">
        <ConnectionPill onOpen={onOpenConnection} />
        <button
          type="button"
          className={`cc-topbar__settings-btn${settingsActive ? ' cc-topbar__settings-btn--active' : ''}`}
          aria-label="连接设置"
          aria-pressed={settingsActive}
          title={settingsActive && !homeDisabled ? '返回总览' : '连接设置'}
          onClick={onToggleSettings}
        >
          <SettingsGearIcon />
        </button>
        {standalone ? <WindowControls actions={windowActions} /> : null}
      </div>
    </header>
  )
}
