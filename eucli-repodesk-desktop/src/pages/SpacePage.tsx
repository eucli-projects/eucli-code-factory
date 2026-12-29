import * as React from 'react'
import type { BranchStatus } from '../api/types.ts'
import type { SpaceTab } from '../app/route.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import { spaceKindLabel, spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { Badge } from '../ui/Badge.tsx'
import { Button } from '../ui/Button.tsx'
import { useConfirm } from '../ui/Confirm.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Tabs } from '../ui/Tabs.tsx'
import { SpaceIcon } from './overview/SpaceIcon.tsx'
import { BranchesTab } from './space/BranchesTab.tsx'
import { FilesTab } from './space/FilesTab.tsx'
import { GitTab } from './space/GitTab.tsx'

export type SpacePageProps = {
  spaceId: string
  tab: SpaceTab
  initialTarget?: string
  onTabChange: (tab: SpaceTab, target?: string) => void
  onBack: () => void
  onTitle: (name: string) => void
}

/** SpacePage 是已登记仓库或开发空间的只读详情页：分支/工作树总览与 Git 视图。 */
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
  const kind = status.data?.kind
  const isFolder = kind === 'folder'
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

  return (
    <section className="cc-page cc-page--wide">
      <header className="cc-space__bar">
        <Button variant="ghost" onClick={() => guardLeaveFiles(onBack)}>
          ← 总览
        </Button>
        <span className="cc-inline">
          {status.data ? (
            <SpaceIcon iconSvg={status.data.iconSvg} root={status.data.root} size="compact" />
          ) : null}
          <h1 className="cc-page__title">{status.data ? spaceName(status.data.root) : '仓库详情'}</h1>
          {kind ? <Badge tone={kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(kind)}</Badge> : null}
        </span>
        <Tabs
          items={tabItems}
          value={effectiveTab}
          onChange={id => {
            const nextTab = id as SpaceTab
            if (nextTab === effectiveTab) return
            guardLeaveFiles(() => onTabChange(nextTab))
          }}
        />
      </header>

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

      <div className="cc-page__body">
        {status.loading ? (
          <Loading />
        ) : effectiveTab === 'branches' ? (
          <BranchesTab
            status={status.data}
            onInspectGit={targetName => onTabChange('git', targetName)}
            onInspectFiles={targetName => onTabChange('files', targetName)}
          />
        ) : effectiveTab === 'git' ? (
          <GitTab
            key={initialTarget ?? ''}
            space={spaceId}
            call={call}
            initialTarget={initialTarget}
            targetsHint={targetsHint}
          />
        ) : (
          <FilesTab
            key={`${spaceId}:${initialTarget ?? ''}`}
            space={spaceId}
            status={status.data}
            call={call}
            initialTarget={isFolder ? undefined : initialTarget}
            onDirectoryChanged={status.refresh}
            onDirtyChange={setFilesDirty}
          />
        )}
      </div>
    </section>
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
