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
import { Loading } from '../../ui/Loading.tsx'
import { Segmented } from '../../ui/Segmented.tsx'
import { ChangesPanel } from './git/ChangesPanel.tsx'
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
  onResetOverrides: () => void
  sidebarHeader: React.ReactNode
  banners?: React.ReactNode
}

type Mode = GitViewMode

function formatTargetLabel(item: GitTarget): string {
  const tags: string[] = []
  if (item.main) tags.push('主分支')
  else if (!item.checkedOut) tags.push('仅分支')
  if (item.detached) tags.push('分离头指针')
  const suffix = tags.length > 0 ? `（${tags.join(' / ')}）` : ''
  return `${item.name}${suffix}${item.problem ? ' · 不可查看' : ''}`
}

function resolveCurrentTarget(list: GitTarget[], selected: string): GitTarget | undefined {
  return list.find(item => item.name === selected) ?? list.find(item => item.main) ?? list[0]
}

/**
 * GitTab 是只读 Git 视图：子仓库选择、分支选择与视图模式切换归入仓库左侧侧边栏，右侧全高展示改动与提交历史。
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
    onResetOverrides,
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
      <SpaceWorkspaceLayout
        sidebarHeader={sidebarHeader}
        sidebarExtra={buildRepoOnlySidebar(repos, activeRepoId, onSelectRepo)}
        banners={banners}
      >
        {fallback}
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

  const sidebarControls = (
    <GitSidebarControls
      repos={repos}
      activeRepoId={activeRepoId}
      onSelectRepo={onSelectRepo}
      list={list}
      current={activeTarget}
      hasWorktree={hasWorktree}
      mode={effectiveMode}
      hasOverrides={spacePrefs.hasOverrides}
      onSelectTarget={handleSelectTarget}
      onSelectMode={handleSelectMode}
      onResetOverrides={onResetOverrides}
    />
  )

  return (
    <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} sidebarExtra={sidebarControls} banners={banners}>
      <div className="cc-git-tab">
        {isUnborn ? (
          <EmptyState
            title="当前分支尚无提交记录"
            detail="该仓库刚刚初始化、还没有产生首次提交；提交后将自动展示工作区改动与提交历史，现在可先在「文件」页签浏览全部磁盘文件。"
          />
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
          />
        )}
      </div>
    </SpaceWorkspaceLayout>
  )
}

function isUnbornTarget(target: GitTarget | undefined): boolean {
  return Boolean(target && !target.head && !target.problem)
}

function buildRepoOnlySidebar(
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

function GitSidebarControls(props: {
  repos: RepoStatus[]
  activeRepoId: string
  onSelectRepo: (repoId: string) => void
  list: GitTarget[]
  current: GitTarget
  hasWorktree: boolean
  mode: Mode
  hasOverrides: boolean
  onSelectTarget: (name: string) => void
  onSelectMode: (mode: Mode) => void
  onResetOverrides: () => void
}): JSX.Element {
  const {
    repos,
    activeRepoId,
    onSelectRepo,
    list,
    current,
    hasWorktree,
    mode,
    hasOverrides,
    onSelectTarget,
    onSelectMode,
    onResetOverrides,
  } = props
  const options = hasWorktree
    ? [
        { value: 'changes', label: '未提交改动' },
        { value: 'history', label: '提交历史' },
      ]
    : [{ value: 'history', label: '提交历史' }]

  return (
    <div className="cc-git-tab__bar">
      <SubRepoPicker repos={repos} activeRepoId={activeRepoId} onSelectRepo={onSelectRepo} />
      <label className="cc-git__picker">
        <span>分支</span>
        <select value={current.name} onChange={event => onSelectTarget(event.target.value)}>
          {list.map(item => (
            <option key={item.name} value={item.name}>
              {formatTargetLabel(item)}
            </option>
          ))}
        </select>
      </label>
      <Segmented
        ariaLabel="查看内容"
        options={options}
        value={mode}
        onChange={value => onSelectMode(value as Mode)}
      />
      {!hasWorktree ? <span className="cc-muted cc-git-tab__hint">该分支未检出到工作树，仅展示提交历史</span> : null}
      {hasOverrides ? (
        <div className="cc-files-memory-bar">
          <span className="cc-files-memory-bar__label">本仓库已独立记忆偏好</span>
          <button type="button" className="cc-files-tree__link" onClick={onResetOverrides}>
            恢复全局默认
          </button>
        </div>
      ) : null}
      {current.problem ? (
        <p className="cc-git__problem" role="alert">
          这个目标当前不可查看：{current.problem}
        </p>
      ) : null}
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
      />
    )
  }
  return (
    <div className="cc-git">
      <aside className="cc-git__side">
        <HistoryPanel
          space={space}
          repo={repo}
          target={target}
          version={version}
          selection={selection}
          onSelect={onSelect}
        />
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
