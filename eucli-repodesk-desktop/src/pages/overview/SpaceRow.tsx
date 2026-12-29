import { shortCommit, spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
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

/** SpaceRow 是紧凑列表视图下的单行仓库条目：左侧展示图标，整行可点击进入，支持 @dnd-kit 指针拖拽排序。 */
export function SpaceRow(props: SpaceItemProps): JSX.Element {
  const { space, draggable, refreshSeq, onOpen, onChanged, onEditIcon } = props
  const item = useSpaceItemState(space, onChanged, refreshSeq)
  const sortable = useSortableSpaceItem(space.id, draggable, onOpen)
  const bad = item.problemCount > 0 || Boolean(item.statusError)
  const rowClass = itemClassName('cc-space-row', bad, draggable, sortable.isDragging)
  const isFolder = item.kind === 'folder'
  const isUnborn = !isFolder && Boolean(item.statusData?.mainBranch) && !item.statusData?.mainCommit

  return (
    <div
      ref={sortable.setNodeRef}
      style={sortable.style}
      data-space-id={space.id}
      className={rowClass}
      {...sortable.interactionProps}
    >
      {draggable ? (
        <span className="cc-drag-handle cc-space-row__handle" title="拖拽调整顺序" aria-hidden="true">
          ⋮⋮
        </span>
      ) : null}

      <SpaceIcon iconSvg={space.iconSvg} root={space.root} size="row" />

      <div className="cc-space-row__main">
        <span className="cc-space-row__identity">
          <strong className="cc-space-row__name">{spaceName(space.root)}</strong>
          <Badge tone={item.kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(item.kind)}</Badge>
          <span className="cc-space-row__path" title={space.root}>
            <Mono>{space.root}</Mono>
          </span>
        </span>
        <span className="cc-space-row__meta">
          <span className="cc-space-row__metric" title={isFolder ? '非 Git 目录' : '工作树 / 分支'}>
            {isFolder ? '—' : item.statusData ? `${item.worktreeCount} / ${item.branchCount}` : '—'}
          </span>
          {item.problemCount > 0 ? <Badge tone="bad">异常 {item.problemCount}</Badge> : null}
          {item.statusError ? <Badge tone="bad">读取失败</Badge> : null}
          <span className="cc-space-row__branch">
            {isFolder ? (
              '只读文件浏览'
            ) : (
              <>
                {item.statusData?.mainBranch ?? '—'}{' '}
                {isUnborn ? <span className="cc-muted">尚无提交</span> : <Mono>{shortCommit(item.statusData?.mainCommit)}</Mono>}
              </>
            )}
          </span>
          <span className="cc-space-row__modified" title="根目录修改时间">
            {formatModifiedDate(space.modifiedAt)}
          </span>
        </span>
      </div>

      <div {...STOP_ITEM_BUBBLE}>
        <Menu
          items={[
            { label: '设置图标', onSelect: onEditIcon },
            { label: '取消登记', onSelect: item.unregister, danger: true },
          ]}
        />
      </div>
    </div>
  )
}
