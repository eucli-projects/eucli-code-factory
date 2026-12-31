import * as React from 'react'
import type { Call } from '../../api/methods.ts'
import type { GitTarget, RepoStatus } from '../../api/types.ts'
import { useFileVersion, useGitData, useGitVersion } from '../../hooks/useGitData.ts'
import type {
  GitViewMode,
  ResolvedSpacePreferences,
  SpaceMemoryPatch,
} from '../../preferences/index.ts'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { IconGitBranch } from '../../ui/Icons.tsx'
import { Loading } from '../../ui/Loading.tsx'
import { Segmented } from '../../ui/Segmented.tsx'
import { Select } from '../../ui/Select.tsx'
import { ChangesMainDetail, ChangesSideBody, useChangesPanelState } from './git/ChangesPanel.tsx'
import { buildGitTargetSelectOptions } from './git/gitTargetOptions.ts'
import { CommitDetailPanel, HistoryPanel } from './git/HistoryPanel.tsx'
import type { Selection } from './git/HistoryPanel.tsx'
import { SpaceWorkspaceLayout, SubRepoPicker } from './SpaceShell.tsx'

export type GitTabProps = {
  space: string
  repo?: string
  repos: RepoStatus[]
  onSelectRepo: (repoId: string) => void
  call: Call
  initialTarget?: string
  /** 由 SpacePage 传入的分支快照指纹：分支新增/移除或提交号变化时自动同步目标列表。 */
  targetsHint?: string
  spacePrefs: ResolvedSpacePreferences
  onPatchMemory: (patch: SpaceMemoryPatch) => void
  sidebarHeader: React.ReactNode
  banners?: React.ReactNode
}

type Mode = GitViewMode

function resolveCurrentTarget(list: GitTarget[], selected: string): GitTarget | undefined {
  return list.find(item => item.name === selected) ?? list.find(item => item.main) ?? list[0]
}

function deriveGitTargetState(list: GitTarget[], selectedTarget: string, preferredMode: Mode) {
  const current = resolveCurrentTarget(list, selectedTarget)
  const currentName = current?.name ?? ''
  const head = current?.head ?? ''
  const isUnborn = isUnbornTarget(current)
  const hasWorktree = Boolean(current && current.checkedOut && current.worktree)
  const effectiveMode: Mode = hasWorktree ? preferredMode : 'history'
  return { current, currentName, head, isUnborn, hasWorktree, effectiveMode }
}

/**
 * GitTab 是只读 Git 视图：
 * 左侧专属侧边栏仅保留导航；中栏顶部控制区与下方列表共用单一稳定骨架，
 * 在加载态、未提交改动与提交历史切换期间永不卸载重挂，避免已展开的下拉框闪关。
 */
export function GitTab(props: GitTabProps): JSX.Element {
  const {
    space,
    repo,
    repos,
    onSelectRepo,
    call,
    initialTarget,
    targetsHint = '',
    spacePrefs,
    onPatchMemory,
    sidebarHeader,
    banners,
  } = props
  const targets = useGitData(
    () => call('gitview.targets', { space, repo }),
    `targets:${space}:${repo ?? ''}:${targetsHint}`,
  )
  const [target, setTarget] = React.useState(initialTarget || spacePrefs.gitTarget)
  const [selection, setSelection] = React.useState<Selection>({ commit: '', file: '' })

  const list = targets.data?.targets ?? []
  const derived = deriveGitTargetState(list, target, spacePrefs.gitMode)
  const { current, currentName, head, isUnborn, hasWorktree, effectiveMode } = derived

  React.useEffect(() => {
    if (list.length > 0 && !list.some(item => item.name === target)) setTarget(list[0].name)
  }, [list, target])

  const version = useGitVersion(call, space, repo, currentName, head !== '')
  useFileVersion(call, space, repo, 'space', undefined, isUnborn, targets.refresh)

  React.useEffect(() => {
    setSelection({ commit: '', file: '' })
  }, [space, repo, currentName])

  const activeRepoId = repo ?? repos[0]?.id ?? ''
  const fallback = renderGitFallback({
    error: targets.error,
    loading: targets.loading && list.length === 0,
    hasCurrent: Boolean(current),
    onRetry: targets.refresh,
  })

  const changesState = useChangesPanelState({
    space,
    repo,
    call,
    target: currentName,
    head,
    version,
    enabled: !fallback && !isUnborn && effectiveMode === 'changes',
  })

  if (fallback && repos.length <= 1) {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <div className="cc-git-tab">{fallback}</div>
      </SpaceWorkspaceLayout>
    )
  }

  const { sideBody, mainBody } = renderGitPanes({
    fallback,
    isUnborn,
    mode: effectiveMode,
    space,
    repo,
    target: currentName,
    version,
    diffLayout: spacePrefs.diffLayout,
    wordWrap: spacePrefs.wordWrap,
    changesState,
    selection,
    onSelect: setSelection,
    onChangeDiffLayout: layout => onPatchMemory({ diffLayout: layout }),
    onToggleWordWrap: wrap => onPatchMemory({ wordWrap: wrap }),
  })

  return (
    <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
      <div className="cc-git-tab">
        <div className="cc-git">
          <aside className="cc-git__side">
            <GitSideControls
              repos={repos}
              activeRepoId={activeRepoId}
              onSelectRepo={onSelectRepo}
              list={list}
              current={fallback ? undefined : current}
              hasWorktree={hasWorktree}
              mode={effectiveMode}
              onSelectTarget={name => {
                setTarget(name)
                onPatchMemory({ gitTarget: name })
              }}
              onSelectMode={nextMode => onPatchMemory({ gitMode: nextMode })}
            />
            <div className="cc-git__side-body">{sideBody}</div>
          </aside>
          <div className="cc-git__main">{mainBody}</div>
        </div>
      </div>
    </SpaceWorkspaceLayout>
  )
}

function isUnbornTarget(target: GitTarget | undefined): boolean {
  return Boolean(target && !target.head && !target.problem)
}

function renderGitFallback(state: {
  error: import('../../backend/errors.ts').BackendError | undefined
  loading: boolean
  hasCurrent: boolean
  onRetry: () => void
}): JSX.Element | null {
  if (state.error) return <ErrorBanner error={state.error} onRetry={state.onRetry} />
  if (state.loading) return <Loading />
  if (!state.hasCurrent) {
    return <EmptyState title="没有可查看的分支" detail="该仓库目前没有可读取的工作树或本地分支。" />
  }
  return null
}

function GitSideControls(props: {
  repos: RepoStatus[]
  activeRepoId: string
  onSelectRepo: (repoId: string) => void
  list: GitTarget[]
  current: GitTarget | undefined
  hasWorktree: boolean
  mode: Mode
  onSelectTarget: (name: string) => void
  onSelectMode: (mode: Mode) => void
}): JSX.Element {
  const {
    repos,
    activeRepoId,
    onSelectRepo,
    list,
    current,
    hasWorktree,
    mode,
    onSelectTarget,
    onSelectMode,
  } = props
  const targetOptions = React.useMemo(() => buildGitTargetSelectOptions(list), [list])
  const modeOptions = hasWorktree
    ? [
        { value: 'changes', label: '未提交改动' },
        { value: 'history', label: '提交历史' },
      ]
    : [{ value: 'history', label: '提交历史' }]

  return (
    <div className="cc-git__side-controls">
      <div className="cc-git-tab__bar">
        <SubRepoPicker repos={repos} activeRepoId={activeRepoId} onSelectRepo={onSelectRepo} />
        {current ? (
          <>
            <div className="cc-git__picker">
              <span className="cc-git__picker-label">分支</span>
              <Select
                ariaLabel="选择分支"
                leadingIcon={<IconGitBranch size={14} />}
                value={current.name}
                options={targetOptions}
                onChange={onSelectTarget}
              />
            </div>
            <Segmented
              ariaLabel="查看内容"
              options={modeOptions}
              value={mode}
              onChange={value => onSelectMode(value as Mode)}
            />
            {!hasWorktree ? (
              <span className="cc-muted cc-git-tab__hint">该分支未检出到工作树，仅展示提交历史</span>
            ) : null}
            {current.problem ? (
              <p className="cc-git__problem" role="alert">
                这个目标当前不可查看：{current.problem}
              </p>
            ) : null}
          </>
        ) : null}
      </div>
    </div>
  )
}

function renderGitPanes(params: {
  fallback: JSX.Element | null
  isUnborn: boolean
  mode: Mode
  space: string
  repo?: string
  target: string
  version: number
  diffLayout: ResolvedSpacePreferences['diffLayout']
  wordWrap: boolean
  changesState: ReturnType<typeof useChangesPanelState>
  selection: Selection
  onSelect: (selection: Selection) => void
  onChangeDiffLayout: (layout: ResolvedSpacePreferences['diffLayout']) => void
  onToggleWordWrap: (wrap: boolean) => void
}): { sideBody: React.ReactNode; mainBody: React.ReactNode } {
  const {
    fallback,
    isUnborn,
    mode,
    space,
    repo,
    target,
    version,
    diffLayout,
    wordWrap,
    changesState,
    selection,
    onSelect,
    onChangeDiffLayout,
    onToggleWordWrap,
  } = params

  if (fallback) {
    return { sideBody: fallback, mainBody: null }
  }
  if (isUnborn) {
    return {
      sideBody: (
        <EmptyState
          title="当前分支尚无提交记录"
          detail="该仓库刚刚初始化、还没有产生首次提交；提交后将自动展示工作区改动与提交历史，现在可先在「文件」页签浏览全部磁盘文件。"
        />
      ),
      mainBody: <p className="cc-muted">产生首次提交后，这里显示文件改动与提交历史。</p>,
    }
  }
  if (mode === 'changes') {
    return {
      sideBody: (
        <ChangesSideBody
          status={changesState.status}
          picked={changesState.picked}
          onPick={changesState.setPicked}
        />
      ),
      mainBody: (
        <ChangesMainDetail
          space={space}
          repo={repo}
          target={target}
          version={version}
          tick={changesState.tick}
          chosen={changesState.chosen}
          diffLayout={diffLayout}
          wordWrap={wordWrap}
          onChangeDiffLayout={onChangeDiffLayout}
          onToggleWordWrap={onToggleWordWrap}
        />
      ),
    }
  }
  return {
    sideBody: (
      <HistoryPanel
        space={space}
        repo={repo}
        target={target}
        version={version}
        selection={selection}
        onSelect={onSelect}
      />
    ),
    mainBody: (
      <CommitDetailPanel
        space={space}
        repo={repo}
        target={target}
        commit={selection.commit}
        file={selection.file}
        diffLayout={diffLayout}
        wordWrap={wordWrap}
        onChangeDiffLayout={onChangeDiffLayout}
        onToggleWordWrap={onToggleWordWrap}
      />
    ),
  }
}
