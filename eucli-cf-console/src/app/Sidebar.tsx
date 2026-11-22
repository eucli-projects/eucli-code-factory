import * as React from 'react'
import type { Route } from './route.ts'

type SidebarItem = { page: 'overview' | 'jobs' | 'feedback' | 'guides' | 'connection'; label: string }

const MAIN_ITEMS: SidebarItem[] = [
  { page: 'overview', label: '总览' },
  { page: 'jobs', label: '作业中心' },
  { page: 'feedback', label: '体系反馈' },
  { page: 'guides', label: '指南' },
]

const TAIL_ITEM: SidebarItem = { page: 'connection', label: '连接设置' }

export type SidebarProps = {
  route: Route
  onNavigate: (route: Route) => void
  locked: boolean
}

/** Sidebar 是左侧导航；未完成连接设置时禁用其他项。 */
export function Sidebar(props: SidebarProps): JSX.Element {
  const { route, onNavigate, locked } = props

  const isCurrent = (page: SidebarItem['page']) => {
    if (page === 'overview') return route.page === 'overview' || route.page === 'space'
    return route.page === page
  }

  const renderItem = (entry: SidebarItem) => {
    const blocked = locked && entry.page !== 'connection'
    return (
      <button
        key={entry.page}
        type="button"
        className={`cc-sidebar__item${isCurrent(entry.page) ? ' cc-sidebar__item--active' : ''}`}
        aria-current={isCurrent(entry.page) ? 'page' : undefined}
        disabled={blocked}
        title={blocked ? '先完成连接设置' : undefined}
        onClick={() => onNavigate({ page: entry.page } as Route)}
      >
        {entry.label}
      </button>
    )
  }

  return (
    <nav className="cc-sidebar" aria-label="主导航">
      {MAIN_ITEMS.map(renderItem)}
      <div className="cc-sidebar__divider" aria-hidden="true" />
      {renderItem(TAIL_ITEM)}
      {locked ? <p className="cc-sidebar__hint">先完成连接设置</p> : null}
    </nav>
  )
}
