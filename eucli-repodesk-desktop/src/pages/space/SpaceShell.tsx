import * as React from 'react'
import type { RepoStatus, Status } from '../../api/types.ts'
import type { SpaceTab } from '../../app/route.ts'
import { spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { IconFolderOpen, IconRepo } from '../../ui/Icons.tsx'
import { Select, type SelectOption } from '../../ui/Select.tsx'
import type { TabItem } from '../../ui/Tabs.tsx'
import { Tabs } from '../../ui/Tabs.tsx'
import { SpaceIcon } from '../overview/SpaceIcon.tsx'

export type SpaceSidebarHeaderProps = {
  status: Status | undefined
  tabItems: TabItem[]
  activeTab: SpaceTab
  onTabChange: (tab: SpaceTab) => void
  onBack: () => void
  onOpenFolder: () => void
}

/**
 * SpaceSidebarHeader 是点进仓库后专属左侧侧边栏的顶部公共区域：
 * 承载返回总览、打开本机文件夹、仓库身份（图标、名称、形态徽标）与 文件 / Git 纵向导航。
 */
export function SpaceSidebarHeader(props: SpaceSidebarHeaderProps): JSX.Element {
  const { status, tabItems, activeTab, onTabChange, onBack, onOpenFolder } = props
  const name = status ? spaceName(status.root) : '仓库详情'
  const kind = status?.kind

  return (
    <div className="cc-space-sidebar__header">
      <div className="cc-space-sidebar__top">
        <Button variant="ghost" className="cc-space-sidebar__back" onClick={onBack}>
          ← 总览
        </Button>
        {status ? (
          <Button
            variant="ghost"
            className="cc-space-sidebar__open-folder"
            aria-label="打开文件夹"
            title={`在文件管理器中打开：${status.root}`}
            onClick={onOpenFolder}
          >
            <IconFolderOpen size={14} />
            <span>打开文件夹</span>
          </Button>
        ) : null}
      </div>
      <div className="cc-space-sidebar__identity">
        {status ? <SpaceIcon iconSvg={status.iconSvg} root={status.root} size="compact" /> : null}
        <div className="cc-space-sidebar__title-wrap">
          <h1 className="cc-space-sidebar__title" title={status?.root ?? name}>
            {name}
          </h1>
          {kind ? (
            <Badge tone={kind === 'multi-repo' ? 'ok' : 'neutral'}>
              {spaceKindLabel(kind, status?.repos.length)}
            </Badge>
          ) : null}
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

/** SubRepoPicker 在多仓库目录的 Git 控制区顶部提供子仓库下拉切换（单仓库或文件夹时自动隐藏）。 */
export function SubRepoPicker(props: {
  repos: RepoStatus[]
  activeRepoId: string
  onSelectRepo: (repoId: string) => void
}): JSX.Element | null {
  const { repos, activeRepoId, onSelectRepo } = props
  const options = React.useMemo<SelectOption[]>(
    () =>
      repos.map(repo => ({
        value: repo.id,
        label: repo.name,
        badges: [{ text: `${repo.branches.length} 分支`, tone: 'neutral' }],
        title: repo.root,
      })),
    [repos],
  )
  if (repos.length <= 1) return null
  return (
    <div className="cc-git__picker">
      <span className="cc-git__picker-label">子仓库（{repos.length}）</span>
      <Select
        ariaLabel="选择子仓库"
        leadingIcon={<IconRepo size={14} />}
        value={activeRepoId}
        options={options}
        onChange={onSelectRepo}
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
