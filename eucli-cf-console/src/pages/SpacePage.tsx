import * as React from 'react'
import type { SpaceTab } from '../app/route.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import { shortCommit, spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { useJobTracker } from '../jobs/JobTracker.tsx'
import { Button } from '../ui/Button.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Mono } from '../ui/Mono.tsx'
import { Tabs } from '../ui/Tabs.tsx'
import { BranchesTab } from './space/BranchesTab.tsx'
import { PrsTab } from './space/PrsTab.tsx'
import { TasksTab } from './space/TasksTab.tsx'

export type SpacePageProps = {
  spaceId: string
  tab: SpaceTab
  onTabChange: (tab: SpaceTab) => void
  onBack: () => void
  onTitle: (name: string) => void
}

/**
 * SpacePage 是开发空间详情：页面级持有状态、PR、进行中作业三份数据，传给各标签页。
 */
export function SpacePage(props: SpacePageProps): JSX.Element {
  const { spaceId, tab, onTabChange, onBack, onTitle } = props
  const call = useCall()
  const { version } = useJobTracker()

  const status = usePolling(
    () => call('spaces.status', { space: spaceId }),
    POLL.space,
    'status:' + spaceId,
  )
  const prs = usePolling(
    () => call('prs.list', { space: spaceId, status: 'all' }),
    POLL.space,
    'prs:' + spaceId,
  )
  const activeJobs = usePolling(
    () => call('jobs.list', { space: spaceId, state: 'active', limit: 200 }),
    POLL.space,
    'jobs:' + spaceId,
  )

  // 作业结束后刷新页面级数据。
  React.useEffect(() => {
    status.refresh()
    prs.refresh()
    activeJobs.refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version])

  // 拿到 status 后上报空间名，供顶栏显示。
  React.useEffect(() => {
    if (status.data) onTitle(spaceName(status.data.root))
  }, [onTitle, status.data])

  const branchCount = status.data?.branches.length ?? 0
  const openPRCount = prs.data?.items.filter(item => item.status === 'open').length ?? 0
  const problems = status.data?.problems ?? []

  return (
    <section className="cc-page">
      <header className="cc-page__header">
        <Button variant="ghost" onClick={onBack}>
          ← 总览
        </Button>
      </header>

      <div className="cc-space__head">
        <h1 className="cc-page__title">{status.data ? spaceName(status.data.root) : '开发空间'}</h1>
        {status.data ? (
          <div className="cc-space__meta">
            <Mono>{status.data.root}</Mono>
            <span>主分支 {status.data.mainBranch}</span>
            <Mono>{shortCommit(status.data?.mainCommit)}</Mono>
          </div>
        ) : null}
      </div>

      {problems.length > 0 ? (
        <div className="cc-problems" role="alert">
          <strong className="cc-problems__title">开发空间存在异常</strong>
          <ul className="cc-problems__list">
            {problems.map(problem => (
              <li key={problem}>{problem}</li>
            ))}
          </ul>
        </div>
      ) : null}

      {status.error ? <ErrorBanner error={status.error} onRetry={status.refresh} /> : null}

      <Tabs
        items={[
          { id: 'branches', label: `分支（${branchCount}）` },
          { id: 'prs', label: `PR（${openPRCount}）` },
          { id: 'tasks', label: '任务' },
        ]}
        value={tab}
        onChange={id => onTabChange(id as SpaceTab)}
      />

      {status.loading ? (
        <Loading />
      ) : tab === 'branches' ? (
        <BranchesTab
          space={spaceId}
          status={status.data}
          prs={prs.data?.items ?? []}
          activeJobs={activeJobs.data?.items ?? []}
          onOpenPrs={() => onTabChange('prs')}
          onChanged={() => {
            status.refresh()
            prs.refresh()
            activeJobs.refresh()
          }}
        />
      ) : tab === 'prs' ? (
        <PrsTab
          space={spaceId}
          prs={prs.data?.items ?? []}
          onChanged={() => {
            status.refresh()
            prs.refresh()
            activeJobs.refresh()
          }}
        />
      ) : (
        <TasksTab space={spaceId} />
      )}
    </section>
  )
}
