import * as React from 'react'

export type TabItem = { id: string; label: string }

/** Tabs 是横向标签页。 */
export function Tabs(props: { items: TabItem[]; value: string; onChange: (id: string) => void }): JSX.Element {
  const { items, value, onChange } = props
  return (
    <div className="cc-tabs" role="tablist">
      {items.map(item => (
        <button
          key={item.id}
          type="button"
          role="tab"
          aria-selected={item.id === value}
          className={`cc-tabs__tab${item.id === value ? ' cc-tabs__tab--active' : ''}`}
          onClick={() => onChange(item.id)}
        >
          {item.label}
        </button>
      ))}
    </div>
  )
}
