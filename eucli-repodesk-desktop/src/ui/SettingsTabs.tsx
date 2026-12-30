import * as React from 'react'

export type SettingsTabItem<T extends string> = {
  id: T
  label: string
}

type SettingsTabsProps<T extends string> = {
  items: ReadonlyArray<SettingsTabItem<T>>
  value: T
  onChange: (value: T) => void
  ariaLabel: string
}

/** 胶囊式设置分类标签栏：对齐模板应用，支持方向键/Home/End 键盘导航。 */
export function SettingsTabs<T extends string>(props: SettingsTabsProps<T>): JSX.Element {
  const { items, value, onChange, ariaLabel } = props
  const selectedIndex = Math.max(
    0,
    items.findIndex(item => item.id === value),
  )

  const focusTab = React.useCallback(
    (index: number) => {
      const item = items[index]
      if (!item) return
      onChange(item.id)
      document.getElementById(`cc-settings-tab-${item.id}`)?.focus()
    },
    [items, onChange],
  )

  const onKeyDown = React.useCallback(
    (event: React.KeyboardEvent<HTMLDivElement>) => {
      if (!items.length) return
      if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
        event.preventDefault()
        focusTab((selectedIndex - 1 + items.length) % items.length)
        return
      }
      if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
        event.preventDefault()
        focusTab((selectedIndex + 1) % items.length)
        return
      }
      if (event.key === 'Home') {
        event.preventDefault()
        focusTab(0)
        return
      }
      if (event.key === 'End') {
        event.preventDefault()
        focusTab(items.length - 1)
      }
    },
    [focusTab, items.length, selectedIndex],
  )

  return (
    <div className="cc-settings-toolbar">
      <div className="cc-settings-tabs" role="tablist" aria-label={ariaLabel} onKeyDown={onKeyDown}>
        {items.map(item => {
          const selected = item.id === value
          return (
            <button
              key={item.id}
              type="button"
              className="cc-settings-tab"
              role="tab"
              id={`cc-settings-tab-${item.id}`}
              aria-selected={selected}
              aria-controls={`cc-settings-panel-${item.id}`}
              tabIndex={selected ? 0 : -1}
              onClick={() => onChange(item.id)}
            >
              {item.label}
            </button>
          )
        })}
      </div>
    </div>
  )
}
