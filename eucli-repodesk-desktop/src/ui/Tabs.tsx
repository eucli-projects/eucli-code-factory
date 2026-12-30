export type TabItem = { id: string; label: string }

/** Tabs 支持横向标签页或仓库侧边栏纵向导航。 */
export function Tabs(props: {
  items: TabItem[]
  value: string
  orientation?: 'horizontal' | 'vertical'
  onChange: (id: string) => void
}): JSX.Element {
  const { items, value, orientation = 'horizontal', onChange } = props
  const rootClass = orientation === 'vertical' ? 'cc-tabs cc-tabs--vertical' : 'cc-tabs'
  return (
    <div className={rootClass} role="tablist" aria-orientation={orientation}>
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
