import * as React from 'react'
import type { SpaceTab } from '../app/route.ts'
import type { Registration } from '../api/types.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { shortCommit, spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { useJobTracker } from '../jobs/JobTracker.tsx'
import { Button } from '../ui/Button.tsx'
import { AsyncButton } from '../ui/AsyncButton.tsx'
import { EmptyState } from '../ui/EmptyState.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Menu } from '../ui/Menu.tsx'
import { Mono } from '../ui/Mono.tsx'
import { useConfirm } from '../ui/Confirm.tsx'
import { useToast } from '../ui/Toast.tsx'
import { InitSpaceDialog } from './dialogs/InitSpaceDialog.tsx'
import { RegisterSpaceDialog } from './dialogs/RegisterSpaceDialog.tsx'

export type OverviewPageProps = {
  onOpenSpace: (spaceId: string, tab: SpaceTab) => void
}

/** OverviewPage 列出全部开发空间，每张卡片自己轮询状态与待处理 PR。 */
export function OverviewPage(props: OverviewPageProps): JSX.Element {
  const { onOpenSpace } = props
  const call = useCall()
  const { version } = useJobTracker()

  const spaces = usePolling(() => call('spaces.list', {}), POLL.overview, 'spaces')
  const activeJobs = usePolling(
    () => call('jobs.list', { state: 'active', limit: 200 }),
    POLL.overview,
    'active-jobs',
  )

  const [dialog, setDialog] = React.useState<'init' | 'register' | undefined>(undefined)

  // 作业结束后刷新列表。
  React.useEffect(() => {
    spaces.refresh()
    activeJobs.refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version])

  const counts = React.useMemo(() => {
    const map = new Map<string, number>()
    for (const job of activeJobs.data?.items ?? []) {
      if (!job.space) continue
      map.set(job.space, (map.get(job.space) ?? 0) + 1)
    }
    return map
  }, [activeJobs.data])

  const onRegistered = React.useCallback(() => {
    spaces.refresh()
  }, [spaces])

  const list = spaces.data ?? []

  return (
    <section className="cc-page">
      <header className="cc-page__header">
        <h1 className="cc-page__title">开发空间</h1>
        <div className="cc-page__actions">
          <Button variant="primary" onClick={() => setDialog('init')}>
            新建开发空间
          </Button>
          <Button onClick={() => setDialog('register')}>登记已有空间</Button>
        </div>
      </header>

      {spaces.error ? <ErrorBanner error={spaces.error} onRetry={spaces.refresh} /> : null}

      {spaces.loading ? (
        <Loading />
      ) : list.length === 0 ? (
        <EmptyState
          title="还没有登记的开发空间"
          detail="新建一个，或登记已有的开发空间"
          action={
            <div className="cc-page__actions">
              <Button variant="primary" onClick={() => setDialog('init')}>
                新建开发空间
              </Button>
              <Button onClick={() => setDialog('register')}>登记已有空间</Button>
            </div>
          }
        />
      ) : (
        <div className="cc-cards">
          {list.map(space => (
            <SpaceCard
              key={space.id}
              space={space}
              activeCount={counts.get(space.id) ?? 0}
              onOpen={() => onOpenSpace(space.id, 'branches')}
              onChanged={onRegistered}
            />
          ))}
        </div>
      )}

      {dialog === 'init' ? (
        <InitSpaceDialog onClose={() => setDialog(undefined)} onSubmitted={onRegistered} />
      ) : null}
      {dialog === 'register' ? (
        <RegisterSpaceDialog onClose={() => setDialog(undefined)} onRegistered={onRegistered} />
      ) : null}
    </section>
  )
}

type SpaceCardProps = {
  space: Registration
  activeCount: number
  onOpen: () => void
  onChanged: () => void
}

/** SpaceCard 是一张开发空间卡片：自己轮询状态与待处理 PR。 */
function SpaceCard(props: SpaceCardProps): JSX.Element {
  const { space, activeCount, onOpen, onChanged } = props
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()
  const { version } = useJobTracker()

  const status = usePolling(
    () => call('spaces.status', { space: space.id }),
    POLL.overview,
    'status:' + space.id,
  )
  const prs = usePolling(
    () => call('prs.list', { space: space.id, status: 'open' }),
    POLL.overview,
    'prs:' + space.id,
  )

  React.useEffect(() => {
    status.refresh()
    prs.refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version])

  const unregister = React.useCallback(async () => {
    const ok = await confirm({
      title: '取消登记开发空间',
      message: `只从服务器登记中移除，不删除磁盘上的开发空间：${space.root}`,
      confirmLabel: '取消登记',
      danger: true,
    })
    if (!ok) return
    await call('spaces.unregister', { space: space.id })
    toast.success('已取消登记')
    onChanged()
  }, [call, confirm, onChanged, space.id, space.root, toast])

  const problemCount = status.data?.problems.length ?? 0
  const cardClass = `cc-card${problemCount > 0 ? ' cc-card--bad' : ''}`

  return (
    <article className={cardClass}>
      <header className="cc-card__header">
        <div className="cc-card__heading">
          <strong className="cc-card__name">{spaceName(space.root)}</strong>
          <Mono>{space.root}</Mono>
        </div>
        <Menu items={[{ label: '取消登记', onSelect: unregister, danger: true }]} />
      </header>

      <button type="button" className="cc-card__body" onClick={onOpen}>
        <dl className="cc-card__stats">
          <div className="cc-card__stat">
            <dt>活跃分支</dt>
            <dd>{status.data ? status.data.branches.length : '—'}</dd>
          </div>
          <div className="cc-card__stat">
            <dt>待处理 PR</dt>
            <dd>{prs.data ? prs.data.items.length : '—'}</dd>
          </div>
          <div className="cc-card__stat">
            <dt>进行中作业</dt>
            <dd>{activeCount}</dd>
          </div>
          <div className="cc-card__stat">
            <dt>异常</dt>
            <dd className={problemCount > 0 ? 'cc-card__stat--bad' : undefined}>
              {status.data ? problemCount : '—'}
            </dd>
          </div>
        </dl>
        <div className="cc-card__footer">
          <span>主分支 {status.data?.mainBranch ?? '—'}</span>
          <Mono>{shortCommit(status.data?.mainCommit)}</Mono>
        </div>
      </button>

      {status.error ? <CardError error={status.error} onRetry={status.refresh} /> : null}
    </article>
  )
}

/** CardError 是卡片内的紧凑错误条。 */
function CardError(props: { error: BackendError; onRetry: () => void }): JSX.Element {
  return (
    <div className="cc-card__error">
      <ErrorBanner error={props.error} onRetry={props.onRetry} />
    </div>
  )
}
