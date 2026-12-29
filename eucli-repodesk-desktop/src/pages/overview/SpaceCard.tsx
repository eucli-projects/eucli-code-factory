import type { BackendError } from '../../backend/errors.ts'
import { shortCommit, spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { Menu } from '../../ui/Menu.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { formatModifiedDate } from './overviewModel.ts'
import {
  type SpaceItemProps,
  dragBindings,
  itemClassName,
  useSpaceItemState,
} from './useSpaceItem.ts'

export type { SpaceItemDragProps, SpaceItemProps } from './useSpaceItem.ts'

/** SpaceCard 是一张仓库/开发空间卡片：轮询其工作树与分支状态，并支持拖拽排序。 */
export function SpaceCard(props: SpaceItemProps): JSX.Element {
  const { space, onOpen, onChanged, drag } = props
  const item = useSpaceItemState(space, onChanged)
  const cardClass = itemClassName('cc-card', item.problemCount > 0, drag)

  return (
    <article className={cardClass} {...dragBindings(drag)}>
      <header className="cc-card__header">
        <div className="cc-card__heading">
          <span className="cc-inline">
            {drag.draggable ? (
              <span className="cc-drag-handle" title="拖拽调整顺序" aria-hidden="true">
                ⋮⋮
              </span>
            ) : null}
            <strong className="cc-card__name">{spaceName(space.root)}</strong>
            <Badge tone={item.kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(item.kind)}</Badge>
          </span>
          <Mono>{space.root}</Mono>
        </div>
        <Menu items={[{ label: '取消登记', onSelect: item.unregister, danger: true }]} />
      </header>

      <button type="button" className="cc-card__body" onClick={onOpen}>
        <dl className="cc-card__stats">
          <div className="cc-card__stat">
            <dt>工作树</dt>
            <dd>{item.statusData ? item.worktreeCount : '—'}</dd>
          </div>
          <div className="cc-card__stat">
            <dt>分支</dt>
            <dd>{item.statusData ? item.branchCount : '—'}</dd>
          </div>
          <div className="cc-card__stat">
            <dt>异常</dt>
            <dd className={item.problemCount > 0 ? 'cc-card__stat--bad' : undefined}>
              {item.statusData ? item.problemCount : '—'}
            </dd>
          </div>
        </dl>
        <div className="cc-card__footer">
          <span>主分支 {item.statusData?.mainBranch ?? '—'}</span>
          <Mono>{shortCommit(item.statusData?.mainCommit)}</Mono>
          <span className="cc-card__modified" title="根目录修改时间">
            {formatModifiedDate(space.modifiedAt)}
          </span>
        </div>
      </button>

      {item.statusError ? <CardError error={item.statusError} onRetry={item.refreshStatus} /> : null}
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
