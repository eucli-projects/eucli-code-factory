import * as React from 'react'
import type { Status } from '../../api/types.ts'
import type { SpaceTab } from '../../app/route.ts'
import { spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import type { TabItem } from '../../ui/Tabs.tsx'
import { Tabs } from '../../ui/Tabs.tsx'
import { SpaceIcon } from '../overview/SpaceIcon.tsx'

export type SpaceSidebarHeaderProps = {
  status: Status | undefined
  tabItems: TabItem[]
  activeTab: SpaceTab
  onTabChange: (tab: SpaceTab) => void
  onBack: () => void
}

/**
 * SpaceSidebarHeader 是点进仓库后专属左侧侧边栏的顶部公共区域：
 * 承载返回总览、仓库身份（图标、名称、形态徽标）与 文件 / Git / 分支 纵向导航。
 */
export function SpaceSidebarHeader(props: SpaceSidebarHeaderProps): JSX.Element {
  const { status, tabItems, activeTab, onTabChange, onBack } = props
  const name = status ? spaceName(status.root) : '仓库详情'
  const kind = status?.kind

  return (
    <div className="cc-space-sidebar__header">
      <div className="cc-space-sidebar__top">
        <Button variant="ghost" className="cc-space-sidebar__back" onClick={onBack}>
          ← 总览
        </Button>
      </div>
      <div className="cc-space-sidebar__identity">
        {status ? <SpaceIcon iconSvg={status.iconSvg} root={status.root} size="compact" /> : null}
        <div className="cc-space-sidebar__title-wrap">
          <h1 className="cc-space-sidebar__title" title={status?.root ?? name}>
            {name}
          </h1>
          {kind ? <Badge tone={kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(kind)}</Badge> : null}
        </div>
      </div>
      <Tabs
        orientation="vertical"
        items={tabItems}
        value={activeTab}
        onChange={id => onTabChange(id as SpaceTab)}
      />
    </div>
  )
}

export type SpaceWorkspaceLayoutProps = {
  sidebarHeader: React.ReactNode
  sidebarExtra?: React.ReactNode
  banners?: React.ReactNode
  children: React.ReactNode
}

/**
 * SpaceWorkspaceLayout 统一仓库详情页的「左侧专属侧边栏 + 右侧全高工作区」双栏骨架。
 */
export function SpaceWorkspaceLayout(props: SpaceWorkspaceLayoutProps): JSX.Element {
  const { sidebarHeader, sidebarExtra, banners, children } = props
  return (
    <div className="cc-space-layout">
      <aside className="cc-space-sidebar" aria-label="仓库导航与视图控制">
        {sidebarHeader}
        {sidebarExtra ? <div className="cc-space-sidebar__section">{sidebarExtra}</div> : null}
      </aside>
      <div className="cc-space-main">
        {banners}
        <div className="cc-space-main__body">{children}</div>
      </div>
    </div>
  )
}
