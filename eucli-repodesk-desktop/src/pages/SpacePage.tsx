import * as React from 'react'
import type { BranchStatus } from '../api/types.ts'
import type { SpaceTab } from '../app/route.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import { spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { useConfirm } from '../ui/Confirm.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { BranchesTab } from './space/BranchesTab.tsx'
import { FilesTab } from './space/FilesTab.tsx'
import { GitTab } from './space/GitTab.tsx'
import { SpaceSidebarHeader, SpaceWorkspaceLayout } from './space/SpaceShell.tsx'

export type SpacePageProps = {
  spaceId: string
  tab: SpaceTab
  initialTarget?: string
  onTabChange: (tab: SpaceTab, target?: string) => void
  onBack: () => void
  onTitle: (name: string) => void
}

/** SpacePage 是已登记仓库或开发空间的详情页：左侧专属侧边栏承载导航与视图控制，右侧全高展示内容。 */
export function SpacePage(props: SpacePageProps): JSX.Element {
  const { spaceId, tab, initialTarget, onTabChange, onBack, onTitle } = props
  const call = useCall()
  const confirm = useConfirm()
  const [filesDirty, setFilesDirty] = React.useState(false)

  const status = usePolling(
    () => call('spaces.status', { space: spaceId }),
    POLL.space,
    'status:' + spaceId,
  )

  React.useEffect(() => {
    if (status.data) onTitle(spaceName(status.data.root))
  }, [onTitle, status.data])

  const branches = status.data?.branches ?? []
  const problems = status.data?.problems ?? []
  const isFolder = status.data?.kind === 'folder'
  const effectiveTab: SpaceTab = isFolder ? 'files' : tab
  const targetsHint = buildTargetsHint(branches)
  const tabItems = buildSpaceTabs(isFolder, branches.length)

  const guardLeaveFiles = (action: () => void): void => {
    if (effectiveTab !== 'files' || !filesDirty) {
      action()
      return
    }
    void confirm({
      title: '放弃未保存的文件改动？',
      message: '当前文件标签页还有未保存的编辑内容，离开后将丢弃这些改动。',
      confirmLabel: '放弃并离开',
      danger: true,
    }).then(ok => {
      if (!ok) return
      setFilesDirty(false)
      action()
    })
  }

  const sidebarHeader = (
    <SpaceSidebarHeader
      status={status.data}
      tabItems={tabItems}
      activeTab={effectiveTab}
      onBack={() => guardLeaveFiles(onBack)}
      onTabChange={nextTab => {
        if (nextTab === effectiveTab) return
        guardLeaveFiles(() => onTabChange(nextTab))
      }}
    />
  )

  const banners = (
    <>
      {problems.length > 0 ? (
        <div className="cc-problems" role="alert">
          <strong className="cc-problems__title">检测到工作树异常</strong>
          <ul className="cc-problems__list">
            {problems.map(problem => (
              <li key={problem}>{problem}</li>
            ))}
          </ul>
        </div>
      ) : null}
      {status.error ? <ErrorBanner error={status.error} onRetry={status.refresh} /> : null}
    </>
  )

  if (status.loading) {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <Loading />
      </SpaceWorkspaceLayout>
    )
  }

  if (effectiveTab === 'branches') {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <div className="cc-space-branches">
          <BranchesTab
            status={status.data}
            onInspectGit={targetName => onTabChange('git', targetName)}
            onInspectFiles={targetName => onTabChange('files', targetName)}
          />
        </div>
      </SpaceWorkspaceLayout>
    )
  }

  if (effectiveTab === 'git') {
    return (
      <GitTab
        key={initialTarget ?? ''}
        space={spaceId}
        call={call}
        initialTarget={initialTarget}
        targetsHint={targetsHint}
        sidebarHeader={sidebarHeader}
        banners={banners}
      />
    )
  }

  return (
    <FilesTab
      key={`${spaceId}:${initialTarget ?? ''}`}
      space={spaceId}
      status={status.data}
      call={call}
      initialTarget={isFolder ? undefined : initialTarget}
      onDirectoryChanged={status.refresh}
      onDirtyChange={setFilesDirty}
      sidebarHeader={sidebarHeader}
      banners={banners}
    />
  )
}

function buildTargetsHint(branches: BranchStatus[]): string {
  return branches.map(b => `${b.name}:${b.head ?? ''}:${b.checkedOut ? 1 : 0}`).join('|')
}

function buildSpaceTabs(isFolder: boolean, branchCount: number): { id: SpaceTab; label: string }[] {
  if (isFolder) return [{ id: 'files', label: '文件' }]
  return [
    { id: 'files', label: '文件' },
    { id: 'git', label: 'Git' },
    { id: 'branches', label: `分支（${branchCount}）` },
  ]
}
