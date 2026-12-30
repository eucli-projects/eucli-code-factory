import * as React from 'react'
import type { Call } from '../../api/methods.ts'
import type { GitTarget } from '../../api/types.ts'
import { useFileVersion, useGitData, useGitVersion } from '../../hooks/useGitData.ts'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { Loading } from '../../ui/Loading.tsx'
import { Segmented } from '../../ui/Segmented.tsx'
import { ChangesPanel } from './git/ChangesPanel.tsx'
import { CommitDetailPanel, HistoryPanel } from './git/HistoryPanel.tsx'
import type { Selection } from './git/HistoryPanel.tsx'
import { SpaceWorkspaceLayout } from './SpaceShell.tsx'

export type GitTabProps = {
  space: string
  call: Call
  initialTarget?: string
  /** 由 SpacePage 传入的分支快照指纹：分支新增/移除或提交号变化时自动同步目标列表。 */
  targetsHint?: string
  sidebarHeader: React.ReactNode
  banners?: React.ReactNode
}

type Mode = 'changes' | 'history'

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
 * GitTab 是只读 Git 视图：分支选择与视图模式切换归入仓库左侧侧边栏，右侧全高展示改动与提交历史。
 */
export function GitTab(props: GitTabProps): JSX.Element {
  const { space, call, initialTarget, targetsHint = '', sidebarHeader, banners } = props
  const targets = useGitData(() => call('gitview.targets', { space }), `targets:${space}:${targetsHint}`)
  const [target, setTarget] = React.useState(initialTarget ?? '')
  const [mode, setMode] = React.useState<Mode>('changes')
  const [selection, setSelection] = React.useState<Selection>({ commit: '', file: '' })

  const list = targets.data?.targets ?? []
  const current = resolveCurrentTarget(list, target)

  React.useEffect(() => {
    if (list.length > 0 && !list.some(item => item.name === target)) setTarget(list[0].name)
  }, [list, target])

  const head = current?.head ?? ''
  const isUnborn = Boolean(current) && head === '' && !current?.problem
  const version = useGitVersion(call, space, current?.name ?? '', head !== '')
  useFileVersion(call, space, 'space', undefined, isUnborn, targets.refresh)

  React.useEffect(() => {
    setSelection({ commit: '', file: '' })
  }, [space, current?.name])

  if (targets.error) {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <ErrorBanner error={targets.error} onRetry={targets.refresh} />
      </SpaceWorkspaceLayout>
    )
  }
  if (targets.loading && list.length === 0) {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <Loading />
      </SpaceWorkspaceLayout>
    )
  }
  if (!current) {
    return (
      <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} banners={banners}>
        <EmptyState title="没有可查看的分支" detail="该仓库目前没有可读取的工作树或本地分支。" />
      </SpaceWorkspaceLayout>
    )
  }

  const hasWorktree = current.checkedOut && Boolean(current.worktree)
  const effectiveMode: Mode = hasWorktree ? mode : 'history'

  const sidebarControls = (
    <GitSidebarControls
      list={list}
      current={current}
      hasWorktree={hasWorktree}
      mode={effectiveMode}
      onSelectTarget={setTarget}
      onSelectMode={setMode}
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
            call={call}
            target={current.name}
            head={head}
            version={version}
            mode={effectiveMode}
            selection={selection}
            onSelect={setSelection}
          />
        )}
      </div>
    </SpaceWorkspaceLayout>
  )
}

function GitSidebarControls(props: {
  list: GitTarget[]
  current: GitTarget
  hasWorktree: boolean
  mode: Mode
  onSelectTarget: (name: string) => void
  onSelectMode: (mode: Mode) => void
}): JSX.Element {
  const { list, current, hasWorktree, mode, onSelectTarget, onSelectMode } = props
  const options = hasWorktree
    ? [
        { value: 'changes', label: '未提交改动' },
        { value: 'history', label: '提交历史' },
      ]
    : [{ value: 'history', label: '提交历史' }]

  return (
    <div className="cc-git-tab__bar">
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
  call: Call
  target: string
  head: string
  version: number
  mode: Mode
  selection: Selection
  onSelect: (selection: Selection) => void
}): JSX.Element {
  const { space, call, target, head, version, mode, selection, onSelect } = props
  if (mode === 'changes') {
    return <ChangesPanel space={space} call={call} target={target} head={head} version={version} />
  }
  return (
    <div className="cc-git">
      <aside className="cc-git__side">
        <HistoryPanel space={space} target={target} version={version} selection={selection} onSelect={onSelect} />
      </aside>
      <div className="cc-git__main">
        <CommitDetailPanel space={space} target={target} commit={selection.commit} file={selection.file} />
      </div>
    </div>
  )
}
