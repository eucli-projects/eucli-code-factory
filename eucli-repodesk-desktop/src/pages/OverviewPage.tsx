import * as React from 'react'
import type { SpaceTab } from '../app/route.ts'
import type { Registration } from '../api/types.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { shortCommit, spaceKindLabel, spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { Badge } from '../ui/Badge.tsx'
import { Button } from '../ui/Button.tsx'
import { EmptyState } from '../ui/EmptyState.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Menu } from '../ui/Menu.tsx'
import { Mono } from '../ui/Mono.tsx'
import { useConfirm } from '../ui/Confirm.tsx'
import { useToast } from '../ui/Toast.tsx'
import { RegisterSpaceDialog } from './dialogs/RegisterSpaceDialog.tsx'

export type OverviewPageProps = {
  onOpenSpace: (spaceId: string, tab: SpaceTab, target?: string) => void
}

/** OverviewPage 列出全部已登记的开发空间与普通本地 Git 仓库。 */
export function OverviewPage(props: OverviewPageProps): JSX.Element {
  const { onOpenSpace } = props
  const call = useCall()

  const spaces = usePolling(() => call('spaces.list', {}), POLL.overview, 'spaces')

  const [registerOpen, setRegisterOpen] = React.useState(false)

  const onRegistered = React.useCallback(() => {
    spaces.refresh()
  }, [spaces])

  const list = spaces.data ?? []

  return (
    <section className="cc-page">
      <header className="cc-page__header">
        <h1 className="cc-page__title">仓库与开发空间</h1>
        <div className="cc-page__actions">
          <Button variant="primary" onClick={() => setRegisterOpen(true)}>
            登记仓库 / 空间
          </Button>
        </div>
      </header>

      {spaces.error ? <ErrorBanner error={spaces.error} onRetry={spaces.refresh} /> : null}

      {spaces.loading ? (
        <Loading />
      ) : list.length === 0 ? (
        <EmptyState
          title="还没有登记的仓库或开发空间"
          detail="登记一个 xxx-dev-space 多分支目录或任意本地 Git 仓库，即可只读查看其全部工作树、分支历史与未提交改动"
          action={
            <Button variant="primary" onClick={() => setRegisterOpen(true)}>
              登记仓库 / 空间
            </Button>
          }
        />
      ) : (
        <div className="cc-cards">
          {list.map(space => (
            <SpaceCard
              key={space.id}
              space={space}
              onOpen={() => onOpenSpace(space.id, 'branches')}
              onChanged={onRegistered}
            />
          ))}
        </div>
      )}

      {registerOpen ? (
        <RegisterSpaceDialog onClose={() => setRegisterOpen(false)} onRegistered={onRegistered} />
      ) : null}
    </section>
  )
}

type SpaceCardProps = {
  space: Registration
  onOpen: () => void
  onChanged: () => void
}

/** SpaceCard 是一张仓库/开发空间卡片：轮询其工作树与分支状态。 */
function SpaceCard(props: SpaceCardProps): JSX.Element {
  const { space, onOpen, onChanged } = props
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()

  const status = usePolling(
    () => call('spaces.status', { space: space.id }),
    POLL.overview,
    'status:' + space.id,
  )

  const unregister = React.useCallback(async () => {
    const ok = await confirm({
      title: '取消登记',
      message: `只从登记列表中移除，不删除磁盘上的任何目录与文件：${space.root}`,
      confirmLabel: '取消登记',
      danger: true,
    })
    if (!ok) return
    await call('spaces.unregister', { space: space.id })
    toast.success('已取消登记')
    onChanged()
  }, [call, confirm, onChanged, space.id, space.root, toast])

  const branches = status.data?.branches ?? []
  const worktreeCount = branches.filter(item => item.checkedOut).length
  const problemCount = status.data?.problems.length ?? 0
  const kind = status.data?.kind ?? space.kind
  const cardClass = `cc-card${problemCount > 0 ? ' cc-card--bad' : ''}`

  return (
    <article className={cardClass}>
      <header className="cc-card__header">
        <div className="cc-card__heading">
          <span className="cc-inline">
            <strong className="cc-card__name">{spaceName(space.root)}</strong>
            <Badge tone={kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(kind)}</Badge>
          </span>
          <Mono>{space.root}</Mono>
        </div>
        <Menu items={[{ label: '取消登记', onSelect: unregister, danger: true }]} />
      </header>

      <button type="button" className="cc-card__body" onClick={onOpen}>
        <dl className="cc-card__stats">
          <div className="cc-card__stat">
            <dt>工作树</dt>
            <dd>{status.data ? worktreeCount : '—'}</dd>
          </div>
          <div className="cc-card__stat">
            <dt>分支</dt>
            <dd>{status.data ? branches.length : '—'}</dd>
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

function CardError(props: { error: BackendError; onRetry: () => void }): JSX.Element {
  return (
    <div className="cc-card__error">
      <ErrorBanner error={props.error} onRetry={props.onRetry} />
    </div>
  )
}
