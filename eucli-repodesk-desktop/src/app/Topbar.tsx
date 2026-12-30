import * as React from 'react'
import { IconClose, IconMaximize, IconMinimize, IconSearch, IconSettings } from '../ui/Icons.tsx'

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
  onToggleSettings: () => void
  windowActions: WindowControlActions
}

function run(action: () => Promise<void> | void) {
  Promise.resolve(action()).catch(() => {})
}

function WindowControls({ actions }: { actions: WindowControlActions }): JSX.Element {
  return (
    <div className="cc-topbar__window-controls" data-window-controls="true" aria-label="窗口控制">
      <button type="button" aria-label="最小化" onClick={() => run(actions.minimize)}>
        <IconMinimize />
      </button>
      <button type="button" aria-label="最大化或还原" onClick={() => run(actions.toggleMaximize)}>
        <IconMaximize />
      </button>
      <button type="button" className="cc-topbar__close" aria-label="关闭到托盘" onClick={() => run(actions.closeToTray)}>
        <IconClose />
      </button>
    </div>
  )
}

/** Topbar 是自绘顶栏：空白处按下左键可拖动窗口，正中常驻全局仓库搜索框，右侧放置齿轮设置入口与窗口控制。 */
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
    onToggleSettings,
    windowActions,
  } = props

  const onPointerDown = React.useCallback(
    (event: React.PointerEvent<HTMLElement>) => {
      if (event.button !== 0) return
      const target = event.target as HTMLElement | null
      if (target?.closest('button, a, input, textarea, select, [role="button"], [data-window-controls="true"]')) return
      run(onStartDragging)
    },
    [onStartDragging],
  )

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
        <IconSearch className="cc-topbar__search-icon" size={14} />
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
            <IconClose size={11} />
          </button>
        ) : null}
      </div>
      <div className="cc-topbar__right">
        <button
          type="button"
          className={`cc-topbar__settings-btn${settingsActive ? ' cc-topbar__settings-btn--active' : ''}`}
          aria-label="设置"
          aria-pressed={settingsActive}
          title={settingsActive && !homeDisabled ? '返回总览' : '设置（连接 / 主题配色 / 壁纸）'}
          onClick={onToggleSettings}
        >
          <IconSettings className="cc-topbar__gear-icon" size={17} />
        </button>
        {standalone ? <WindowControls actions={windowActions} /> : null}
      </div>
    </header>
  )
}
