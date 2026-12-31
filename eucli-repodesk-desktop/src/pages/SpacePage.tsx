import * as React from 'react'
import type { BranchStatus, RepoStatus } from '../api/types.ts'
import type { SpaceTab } from '../app/route.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import {
  resolveSpacePreferences,
  type BrowsePreferencesModel,
  type SpaceMemoryPatch,
} from '../preferences/index.ts'
import { useConfirm } from '../ui/Confirm.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { useToast } from '../ui/Toast.tsx'
import { BranchesTab } from './space/BranchesTab.tsx'
import { FilesTab } from './space/FilesTab.tsx'
import { GitTab } from './space/GitTab.tsx'
import { SpaceSidebarHeader, SpaceWorkspaceLayout, SubRepoPicker } from './space/SpaceShell.tsx'

export type SpacePageProps = {
  spaceId: string
  tab: SpaceTab
  initialRepo?: string
  initialTarget?: string
  browsePrefs: BrowsePreferencesModel
  onPatchSpaceMemory: (spaceId: string, patch: SpaceMemoryPatch) => void
  onResetSpaceOverrides: (spaceId: string) => void
  onTabChange: (tab: SpaceTab, target?: string, repo?: string) => void
  onBack: () => void
  onTitle: (name: string) => void
}

/** SpacePage 是已登记仓库或目录的详情页：左侧专属侧边栏承载导航与子仓库/视图控制，右侧全高展示内容。 */
export function SpacePage(props: SpacePageProps): JSX.Element {
  const {
    spaceId,
    tab,
    initialRepo,
    initialTarget,
    browsePrefs,
    onPatchSpaceMemory,
    onResetSpaceOverrides,
    onTabChange,
    onBack,
    onTitle,
  } = props
  const call = useCall()
  const confirm = useConfirm()
  const toast = useToast()
  const [filesDirty, setFilesDirty] = React.useState(false)
  const [selectedRepoId, setSelectedRepoId] = React.useState(initialRepo ?? '')

  const spacePrefs = React.useMemo(
    () => resolveSpacePreferences(browsePrefs, spaceId),
    [browsePrefs, spaceId],
  )

  const patchMemory = React.useCallback(
    (patch: SpaceMemoryPatch) => onPatchSpaceMemory(spaceId, patch),
    [onPatchSpaceMemory, spaceId],
  )

  const resetOverrides = React.useCallback(
    () => onResetSpaceOverrides(spaceId),
    [onResetSpaceOverrides, spaceId],
  )

  const handleSelectRepo = React.useCallback(
    (nextRepoId: string) => {
      setSelectedRepoId(nextRepoId)
      onPatchSpaceMemory(spaceId, { selectedRepoId: nextRepoId })
    },
    [onPatchSpaceMemory, spaceId],
  )

  const status = usePolling(
    () => call('spaces.status', { space: spaceId }),
    POLL.space,
    'status:' + spaceId,
  )

  React.useEffect(() => {
    if (status.data) onTitle(spaceName(status.data.root))
  }, [onTitle, status.data])

  const view = deriveSpaceViewState(
    status.data,
    selectedRepoId,
    initialRepo,
    spacePrefs.selectedRepoId,
    tab,
  )

  const guardLeaveFiles = (action: () => void): void => {
    if (view.effectiveTab !== 'files' || !filesDirty) {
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

  const handleOpenFolder = React.useCallback(() => {
    void call('spaces.openFolder', { space: spaceId }).catch(error =>
      toast.error(error, '打开文件夹失败'),
    )
  }, [call, spaceId, toast])

  const sidebarHeader = (
    <SpaceSidebarHeader
      status={status.data}
      tabItems={view.tabItems}
      activeTab={view.effectiveTab}
      onBack={() => guardLeaveFiles(onBack)}
      onOpenFolder={handleOpenFolder}
      onTabChange={nextTab => {
        if (nextTab === view.effectiveTab) return
        guardLeaveFiles(() => onTabChange(nextTab, undefined, view.activeRepoOpt))
      }}
    />
  )

  const banners = (
    <SpaceProblemBanners
      problems={status.data?.problems ?? []}
      error={status.error}
      onRetry={status.refresh}
    />
  )

  if (status.loading) {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <Loading />
      </SpaceWorkspaceLayout>
    )
  }

  if (view.effectiveTab === 'branches') {
    return (
      <SpaceWorkspaceLayout
        sidebarHeader={sidebarHeader}
        sidebarExtra={renderRepoSidebar(view.repos, view.activeRepoId, handleSelectRepo)}
        banners={banners}
      >
        <div className="cc-space-branches">
          <BranchesTab
            branches={view.activeBranches}
            activeRepo={view.multiRepo ? view.activeRepo : undefined}
            onInspectGit={targetName => onTabChange('git', targetName, view.activeRepoOpt)}
            onInspectFiles={targetName => onTabChange('files', targetName, view.activeRepoOpt)}
          />
        </div>
      </SpaceWorkspaceLayout>
    )
  }

  if (view.effectiveTab === 'git') {
    return (
      <GitTab
        key={`${view.activeRepoId}:${initialTarget ?? ''}`}
        space={spaceId}
        repo={view.activeRepoOpt}
        repos={view.repos}
        onSelectRepo={nextRepoId => {
          handleSelectRepo(nextRepoId)
          onTabChange('git', undefined, nextRepoId)
        }}
        call={call}
        initialTarget={initialTarget}
        targetsHint={view.targetsHint}
        spacePrefs={spacePrefs}
        onPatchMemory={patchMemory}
        onResetOverrides={resetOverrides}
        sidebarHeader={sidebarHeader}
        banners={banners}
      />
    )
  }

  const filesRepo = view.isFolder ? undefined : resolveFilesInitialRepo(initialRepo, initialTarget, view.activeRepoId)
  return (
    <FilesTab
      key={`${spaceId}:${initialTarget ? `${initialRepo ?? ''}:${initialTarget}` : ''}`}
      space={spaceId}
      status={status.data}
      call={call}
      initialRepo={filesRepo}
      initialTarget={view.isFolder ? undefined : initialTarget}
      spacePrefs={spacePrefs}
      onPatchMemory={patchMemory}
      onResetOverrides={resetOverrides}
      onDirectoryChanged={status.refresh}
      onDirtyChange={setFilesDirty}
      sidebarHeader={sidebarHeader}
      banners={banners}
    />
  )
}

function renderRepoSidebar(
  repos: RepoStatus[],
  activeRepoId: string,
  onSelectRepo: (repoId: string) => void,
): React.ReactNode {
  if (repos.length <= 1) return undefined
  return (
    <div className="cc-git-tab__bar">
      <SubRepoPicker repos={repos} activeRepoId={activeRepoId} onSelectRepo={onSelectRepo} />
    </div>
  )
}

function deriveSpaceViewState(
  statusData: import('../api/types.ts').Status | undefined,
  selectedRepoId: string,
  initialRepo: string | undefined,
  rememberedRepoId: string,
  tab: SpaceTab,
) {
  const repos = statusData?.repos ?? []
  const activeRepo = resolveActiveRepo(repos, selectedRepoId, initialRepo, rememberedRepoId)
  const activeRepoId = activeRepo?.id ?? ''
  const activeBranches = activeRepo?.branches ?? statusData?.branches ?? []
  const isFolder = statusData?.kind === 'folder'
  const effectiveTab: SpaceTab = isFolder ? 'files' : tab
  return {
    repos,
    multiRepo: repos.length > 1,
    activeRepo,
    activeRepoId,
    activeRepoOpt: activeRepoId || undefined,
    activeBranches,
    isFolder,
    effectiveTab,
    targetsHint: buildTargetsHint(activeBranches),
    tabItems: buildSpaceTabs(isFolder, countAllBranches(repos, activeBranches)),
  }
}

function SpaceProblemBanners(props: {
  problems: string[]
  error: BackendError | undefined
  onRetry: () => void
}): JSX.Element {
  const { problems, error, onRetry } = props
  return (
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
      {error ? <ErrorBanner error={error} onRetry={onRetry} /> : null}
    </>
  )
}

function resolveActiveRepo(
  repos: RepoStatus[],
  selectedRepoId: string,
  initialRepo: string | undefined,
  rememberedRepoId: string,
): RepoStatus | undefined {
  return (
    repos.find(repo => repo.id === selectedRepoId) ??
    (initialRepo ? repos.find(repo => repo.id === initialRepo) : undefined) ??
    (rememberedRepoId ? repos.find(repo => repo.id === rememberedRepoId) : undefined) ??
    repos[0]
  )
}

function countAllBranches(repos: RepoStatus[], fallback: BranchStatus[]): number {
  if (repos.length === 0) return fallback.length
  return repos.reduce((sum, repo) => sum + repo.branches.length, 0)
}

function resolveFilesInitialRepo(
  initialRepo: string | undefined,
  initialTarget: string | undefined,
  activeRepoId: string,
): string | undefined {
  if (initialRepo) return initialRepo
  return initialTarget ? activeRepoId || undefined : undefined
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
