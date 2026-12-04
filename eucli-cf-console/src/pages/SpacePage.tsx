import * as React from 'react'
import type { SpaceTab } from '../app/route.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import { spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { Button } from '../ui/Button.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Tabs } from '../ui/Tabs.tsx'
import { BranchesTab } from './space/BranchesTab.tsx'
import { GitTab } from './space/GitTab.tsx'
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
 * SpacePage 是开发空间详情：页面级持有状态与 PR 两份数据，传给各标签页。
 */
export function SpacePage(props: SpacePageProps): JSX.Element {
  const { spaceId, tab, onTabChange, onBack, onTitle } = props
  const call = useCall()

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
  const refresh = () => {
    status.refresh()
    prs.refresh()
  }

  // 拿到 status 后上报空间名，供顶栏显示。
  React.useEffect(() => {
    if (status.data) onTitle(spaceName(status.data.root))
  }, [onTitle, status.data])

  const branchCount = status.data?.branches.length ?? 0
  const openPRCount = prs.data?.items.filter(item => item.status === 'open').length ?? 0
  const problems = status.data?.problems ?? []

  return (
    <section className="cc-page cc-page--wide">
      {/*
       * 一整行搞定：返回、空间名、页签。
       * 路径与主分支不再单独占一行，它们的信息在总览页与「分支」页里都有。
       */}
      <header className="cc-space__bar">
        <Button variant="ghost" onClick={onBack}>
          ← 总览
        </Button>
        <h1 className="cc-page__title">{status.data ? spaceName(status.data.root) : '开发空间'}</h1>
        <Tabs
          items={[
            { id: 'branches', label: `分支（${branchCount}）` },
            { id: 'prs', label: `PR（${openPRCount}）` },
            { id: 'git', label: 'Git' },
            { id: 'tasks', label: '任务' },
          ]}
          value={tab}
          onChange={id => onTabChange(id as SpaceTab)}
        />
      </header>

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

      {/* 顶部与页签固定，只有下面这块随页签切换内容并各自滚动。 */}
      <div className="cc-page__body">
        {status.loading ? (
          <Loading />
        ) : tab === 'branches' ? (
          <BranchesTab
            space={spaceId}
            status={status.data}
            prs={prs.data?.items ?? []}
            onOpenPrs={() => onTabChange('prs')}
            onChanged={refresh}
          />
        ) : tab === 'prs' ? (
          <PrsTab space={spaceId} prs={prs.data?.items ?? []} onChanged={refresh} />
        ) : tab === 'git' ? (
          <GitTab space={spaceId} call={call} />
        ) : (
          <TasksTab space={spaceId} />
        )}
      </div>
    </section>
  )
}
