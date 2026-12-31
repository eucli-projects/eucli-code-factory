import { shortCommit, spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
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

/** SpaceRow 是紧凑列表视图下的单行仓库条目：左侧展示图标，整行可点击进入，支持 @dnd-kit 指针拖拽排序。 */
export function SpaceRow(props: SpaceItemProps): JSX.Element {
  const { space, draggable, refreshSeq, onOpen, onChanged, onEditIcon } = props
  const item = useSpaceItemState(space, onChanged, refreshSeq)
  const sortable = useSortableSpaceItem(space.id, draggable, onOpen)
  const bad = item.problemCount > 0 || Boolean(item.statusError)
  const rowClass = itemClassName('cc-space-row', bad, draggable, sortable.isDragging)
  const isMultiRepo = item.kind === 'multi-repo'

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
          <Badge tone={isMultiRepo ? 'ok' : 'neutral'}>{spaceKindLabel(item.kind, item.repoCount)}</Badge>
          <span className="cc-space-row__path" title={space.root}>
            <Mono>{space.root}</Mono>
          </span>
        </span>
        <SpaceRowMeta item={item} modifiedAt={space.modifiedAt} />
      </div>

      <div className="cc-space-row__actions" {...STOP_ITEM_BUBBLE}>
        <button
          type="button"
          className="cc-icon-action"
          aria-label={`打开文件夹：${spaceName(space.root)}`}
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
  )
}

function SpaceRowMeta(props: { item: SpaceItemState; modifiedAt: number | undefined }): JSX.Element {
  const { item, modifiedAt } = props
  const isFolder = item.kind === 'folder'
  const isMultiRepo = item.kind === 'multi-repo'
  const isUnborn = !isFolder && !isMultiRepo && Boolean(item.statusData?.mainBranch) && !item.statusData?.mainCommit
  const metricTitle = isFolder ? '非 Git 目录' : isMultiRepo ? '子仓库 / 分支' : '工作树 / 分支'
  const metricText = isFolder
    ? '—'
    : item.statusData
      ? `${isMultiRepo ? item.repoCount : item.worktreeCount} / ${item.branchCount}`
      : '—'

  return (
    <span className="cc-space-row__meta">
      <span className="cc-space-row__metric" title={metricTitle}>
        {metricText}
      </span>
      {item.problemCount > 0 ? <Badge tone="bad">异常 {item.problemCount}</Badge> : null}
      {item.statusError ? <Badge tone="bad">读取失败</Badge> : null}
      <span className="cc-space-row__branch">
        {isFolder ? (
          '文件浏览'
        ) : isMultiRepo ? (
          formatRepoPreview(item.repos, item.repoCount, 2, '、')
        ) : (
          <>
            {item.statusData?.mainBranch ?? '—'}{' '}
            {isUnborn ? <span className="cc-muted">尚无提交</span> : <Mono>{shortCommit(item.statusData?.mainCommit)}</Mono>}
          </>
        )}
      </span>
      <span className="cc-space-row__modified" title="根目录修改时间">
        {formatModifiedDate(modifiedAt)}
      </span>
    </span>
  )
}
