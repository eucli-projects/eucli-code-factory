import type { BackendError } from '../../backend/errors.ts'
import { shortCommit, spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { IconFolderOpen } from '../../ui/Icons.tsx'
import { Menu } from '../../ui/Menu.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { formatModifiedDate } from './overviewModel.ts'
import { SpaceIcon } from './SpaceIcon.tsx'
import {
  STOP_ITEM_BUBBLE,
  type SpaceItemProps,
  type SpaceItemState,
  formatRepoPreview,
  itemClassName,
  useSortableSpaceItem,
  useSpaceItemState,
} from './useSpaceItem.ts'

export type { SpaceItemProps } from './useSpaceItem.ts'

/** SpaceCard 是一张仓库/目录卡片：左上展示图标，标题占满顶部宽度，徽标与菜单置于统计区右侧空位，整卡可点击并支持拖拽排序。 */
export function SpaceCard(props: SpaceItemProps): JSX.Element {
  const { space, draggable, refreshSeq, onOpen, onChanged, onEditIcon } = props
  const item = useSpaceItemState(space, onChanged, refreshSeq)
  const sortable = useSortableSpaceItem(space.id, draggable, onOpen)
  const cardClass = itemClassName('cc-card', item.problemCount > 0, draggable, sortable.isDragging)
  const title = spaceName(space.root)
  const isMultiRepo = item.kind === 'multi-repo'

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
          <SpaceCardStats item={item} />
          <div className="cc-card__meta-actions">
            <Badge tone={isMultiRepo ? 'ok' : 'neutral'}>{spaceKindLabel(item.kind, item.repoCount)}</Badge>
            <div className="cc-card__action-btns" {...STOP_ITEM_BUBBLE}>
              <button
                type="button"
                className="cc-icon-action"
                aria-label={`打开文件夹：${title}`}
                title={`在文件管理器中打开：${space.root}`}
                onClick={() => void item.openFolder()}
              >
                <IconFolderOpen size={15} />
              </button>
              <Menu
                items={[
                  { label: '打开文件夹', onSelect: item.openFolder },
                  { label: '设置图标', onSelect: onEditIcon },
                  { label: '取消登记', onSelect: item.unregister, danger: true },
                ]}
              />
            </div>
          </div>
        </div>
        <SpaceCardFooter item={item} modifiedAt={space.modifiedAt} />
      </div>

      {item.statusError ? (
        <div {...STOP_ITEM_BUBBLE}>
          <CardError error={item.statusError} onRetry={item.refreshStatus} />
        </div>
      ) : null}
    </article>
  )
}

function SpaceCardStats(props: { item: SpaceItemState }): JSX.Element {
  const { item } = props
  if (item.kind === 'folder') {
    return <span className="cc-card__folder-hint">普通文件夹 · 文件浏览</span>
  }
  const isMultiRepo = item.kind === 'multi-repo'
  const firstValue = isMultiRepo ? (item.repoCount || '—') : item.statusData ? item.worktreeCount : '—'
  return (
    <dl className="cc-card__stats">
      <div className="cc-card__stat">
        <dt>{isMultiRepo ? '子仓库' : '工作树'}</dt>
        <dd>{firstValue}</dd>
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
  )
}

function SpaceCardFooter(props: { item: SpaceItemState; modifiedAt: number | undefined }): JSX.Element {
  const { item, modifiedAt } = props
  const isUnborn = Boolean(item.statusData?.mainBranch) && !item.statusData?.mainCommit
  return (
    <div className="cc-card__footer">
      {item.kind === 'folder' ? (
        <span>非 Git 本地目录</span>
      ) : item.kind === 'multi-repo' ? (
        <span title={item.repos.map(repo => repo.name).join('、')}>
          {formatRepoPreview(item.repos, item.repoCount, 3, ' · ')}
        </span>
      ) : (
        <>
          <span>主分支 {item.statusData?.mainBranch ?? '—'}</span>
          {isUnborn ? <span className="cc-muted">尚无提交</span> : <Mono>{shortCommit(item.statusData?.mainCommit)}</Mono>}
        </>
      )}
      <span className="cc-card__modified" title="根目录修改时间">
        {formatModifiedDate(modifiedAt)}
      </span>
    </div>
  )
}

function CardError(props: { error: BackendError; onRetry: () => void }): JSX.Element {
  return (
    <div className="cc-card__error">
      <ErrorBanner error={props.error} onRetry={props.onRetry} />
    </div>
  )
}
