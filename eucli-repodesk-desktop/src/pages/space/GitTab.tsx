import * as React from 'react'
import type { Call } from '../../api/methods.ts'
import type { GitTarget, RepoStatus } from '../../api/types.ts'
import { useFileVersion, useGitData, useGitVersion } from '../../hooks/useGitData.ts'
import type {
  DiffLayoutMode,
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
import { ChangesPanel } from './git/ChangesPanel.tsx'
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

/**
 * GitTab 是只读 Git 视图：
 * 左侧专属侧边栏仅保留导航，子仓库/分支选择与未提交改动/提交历史切换固定在中栏顶部，右侧全高展示改动详情。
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
  const mode = spacePrefs.gitMode
  const [selection, setSelection] = React.useState<Selection>({ commit: '', file: '' })

  const list = targets.data?.targets ?? []
  const current = resolveCurrentTarget(list, target)
  const currentName = current?.name ?? ''
  const head = current?.head ?? ''
  const isUnborn = isUnbornTarget(current)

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
  if (fallback) {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <div className="cc-git-tab">
          {repos.length > 1 ? (
            <div className="cc-git">
              <aside className="cc-git__side">
                <div className="cc-git__side-controls">
                  <SubRepoPicker repos={repos} activeRepoId={activeRepoId} onSelectRepo={onSelectRepo} />
                </div>
                <div className="cc-git__side-body">{fallback}</div>
              </aside>
              <div className="cc-git__main" />
            </div>
          ) : (
            fallback
          )}
        </div>
      </SpaceWorkspaceLayout>
    )
  }

  const activeTarget = current as GitTarget
  const hasWorktree = activeTarget.checkedOut && Boolean(activeTarget.worktree)
  const effectiveMode: Mode = hasWorktree ? mode : 'history'

  const handleSelectTarget = (name: string): void => {
    setTarget(name)
    onPatchMemory({ gitTarget: name })
  }

  const handleSelectMode = (nextMode: Mode): void => {
    onPatchMemory({ gitMode: nextMode })
  }

  const sideHeader = (
    <GitSideControls
      repos={repos}
      activeRepoId={activeRepoId}
      onSelectRepo={onSelectRepo}
      list={list}
      current={activeTarget}
      hasWorktree={hasWorktree}
      mode={effectiveMode}
      onSelectTarget={handleSelectTarget}
      onSelectMode={handleSelectMode}
    />
  )

  return (
    <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
      <div className="cc-git-tab">
        {isUnborn ? (
          <div className="cc-git">
            <aside className="cc-git__side">
              {sideHeader}
              <div className="cc-git__side-body">
                <EmptyState
                  title="当前分支尚无提交记录"
                  detail="该仓库刚刚初始化、还没有产生首次提交；提交后将自动展示工作区改动与提交历史，现在可先在「文件」页签浏览全部磁盘文件。"
                />
              </div>
            </aside>
            <div className="cc-git__main">
              <p className="cc-muted">产生首次提交后，这里显示文件改动与提交历史。</p>
            </div>
          </div>
        ) : (
          <GitTabBody
            space={space}
            repo={repo}
            call={call}
            target={activeTarget.name}
            head={head}
            version={version}
            mode={effectiveMode}
            diffLayout={spacePrefs.diffLayout}
            wordWrap={spacePrefs.wordWrap}
            onChangeDiffLayout={layout => onPatchMemory({ diffLayout: layout })}
            onToggleWordWrap={wrap => onPatchMemory({ wordWrap: wrap })}
            selection={selection}
            onSelect={setSelection}
            sideHeader={sideHeader}
          />
        )}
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
  current: GitTarget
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
      </div>
    </div>
  )
}

function GitTabBody(props: {
  space: string
  repo?: string
  call: Call
  target: string
  head: string
  version: number
  mode: Mode
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
  selection: Selection
  onSelect: (selection: Selection) => void
  sideHeader: React.ReactNode
}): JSX.Element {
  const {
    space,
    repo,
    call,
    target,
    head,
    version,
    mode,
    diffLayout,
    wordWrap,
    onChangeDiffLayout,
    onToggleWordWrap,
    selection,
    onSelect,
    sideHeader,
  } = props
  if (mode === 'changes') {
    return (
      <ChangesPanel
        space={space}
        repo={repo}
        call={call}
        target={target}
        head={head}
        version={version}
        diffLayout={diffLayout}
        wordWrap={wordWrap}
        onChangeDiffLayout={onChangeDiffLayout}
        onToggleWordWrap={onToggleWordWrap}
        sideHeader={sideHeader}
      />
    )
  }
  return (
    <div className="cc-git">
      <aside className="cc-git__side">
        {sideHeader}
        <div className="cc-git__side-body">
          <HistoryPanel
            space={space}
            repo={repo}
            target={target}
            version={version}
            selection={selection}
            onSelect={onSelect}
          />
        </div>
      </aside>
      <div className="cc-git__main">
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
      </div>
    </div>
  )
}
