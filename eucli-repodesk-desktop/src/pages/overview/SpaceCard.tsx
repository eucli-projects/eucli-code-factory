import type { BackendError } from '../../backend/errors.ts'
import { shortCommit, spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { Menu } from '../../ui/Menu.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { formatModifiedDate } from './overviewModel.ts'
import {
  STOP_ITEM_BUBBLE,
  type SpaceItemProps,
  itemClassName,
  useSortableSpaceItem,
  useSpaceItemState,
} from './useSpaceItem.ts'

export type { SpaceItemProps } from './useSpaceItem.ts'

/** SpaceCard 是一张仓库/开发空间卡片：整张卡片均可点击进入，支持 @dnd-kit 指针拖拽排序。 */
export function SpaceCard(props: SpaceItemProps): JSX.Element {
  const { space, draggable, onOpen, onChanged } = props
  const item = useSpaceItemState(space, onChanged)
  const sortable = useSortableSpaceItem(space.id, draggable, onOpen)
  const cardClass = itemClassName('cc-card', item.problemCount > 0, draggable, sortable.isDragging)

  return (
    <article
      ref={sortable.setNodeRef}
      style={sortable.style}
      data-space-id={space.id}
      className={cardClass}
      {...sortable.interactionProps}
    >
      <header className="cc-card__header">
        <div className="cc-card__heading">
          <span className="cc-inline">
            {draggable ? (
              <span className="cc-drag-handle" title="拖拽调整顺序" aria-hidden="true">
                ⋮⋮
              </span>
            ) : null}
            <strong className="cc-card__name">{spaceName(space.root)}</strong>
            <Badge tone={item.kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(item.kind)}</Badge>
          </span>
          <Mono>{space.root}</Mono>
        </div>
        <div {...STOP_ITEM_BUBBLE}>
          <Menu items={[{ label: '取消登记', onSelect: item.unregister, danger: true }]} />
        </div>
      </header>

      <div className="cc-card__body">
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
      </div>

      {item.statusError ? (
        <div {...STOP_ITEM_BUBBLE}>
          <CardError error={item.statusError} onRetry={item.refreshStatus} />
        </div>
      ) : null}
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
