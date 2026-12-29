import type { BackendError } from '../../backend/errors.ts'
import { shortCommit, spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { Menu } from '../../ui/Menu.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { formatModifiedDate } from './overviewModel.ts'
import { SpaceIcon } from './SpaceIcon.tsx'
import {
  STOP_ITEM_BUBBLE,
  type SpaceItemProps,
  itemClassName,
  useSortableSpaceItem,
  useSpaceItemState,
} from './useSpaceItem.ts'

export type { SpaceItemProps } from './useSpaceItem.ts'

/** SpaceCard 是一张仓库/开发空间卡片：左上展示图标，标题占满顶部宽度，徽标与菜单置于统计区右侧空位，整卡可点击并支持拖拽排序。 */
export function SpaceCard(props: SpaceItemProps): JSX.Element {
  const { space, draggable, refreshSeq, onOpen, onChanged, onEditIcon } = props
  const item = useSpaceItemState(space, onChanged, refreshSeq)
  const sortable = useSortableSpaceItem(space.id, draggable, onOpen)
  const cardClass = itemClassName('cc-card', item.problemCount > 0, draggable, sortable.isDragging)
  const title = spaceName(space.root)
  const isFolder = item.kind === 'folder'
  const isUnborn = !isFolder && Boolean(item.statusData?.mainBranch) && !item.statusData?.mainCommit

  return (
    <article
      ref={sortable.setNodeRef}
      style={sortable.style}
      data-space-id={space.id}
      className={cardClass}
      {...sortable.interactionProps}
    >
      <header className="cc-card__header">
        {draggable ? (
          <span className="cc-drag-handle cc-card__handle" title="拖拽调整顺序" aria-hidden="true">
            ⋮⋮
          </span>
        ) : null}
        <SpaceIcon iconSvg={space.iconSvg} root={space.root} size="card" />
        <div className="cc-card__heading">
          <strong className="cc-card__name" title={title}>
            {title}
          </strong>
          <Mono>{space.root}</Mono>
        </div>
      </header>

      <div className="cc-card__body">
        <div className="cc-card__stats-row">
          {isFolder ? (
            <span className="cc-card__folder-hint">普通文件夹 · 只读文件浏览</span>
          ) : (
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
          )}
          <div className="cc-card__meta-actions">
            <Badge tone={item.kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(item.kind)}</Badge>
            <div {...STOP_ITEM_BUBBLE}>
              <Menu
                items={[
                  { label: '设置图标', onSelect: onEditIcon },
                  { label: '取消登记', onSelect: item.unregister, danger: true },
                ]}
              />
            </div>
          </div>
        </div>
        <div className="cc-card__footer">
          {isFolder ? (
            <span>非 Git 本地目录</span>
          ) : (
            <>
              <span>主分支 {item.statusData?.mainBranch ?? '—'}</span>
              {isUnborn ? <span className="cc-muted">尚无提交</span> : <Mono>{shortCommit(item.statusData?.mainCommit)}</Mono>}
            </>
          )}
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
