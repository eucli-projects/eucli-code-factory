import { shortCommit, spaceKindLabel, spaceName } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Menu } from '../../ui/Menu.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { formatModifiedDate } from './overviewModel.ts'
import {
  type SpaceItemProps,
  dragBindings,
  itemClassName,
  useSpaceItemState,
} from './useSpaceItem.ts'

/** SpaceRow 是紧凑列表视图下的单行仓库条目：高密度展示核心信息并支持拖拽排序。 */
export function SpaceRow(props: SpaceItemProps): JSX.Element {
  const { space, onOpen, onChanged, drag } = props
  const item = useSpaceItemState(space, onChanged)
  const bad = item.problemCount > 0 || Boolean(item.statusError)
  const rowClass = itemClassName('cc-space-row', bad, drag)

  return (
    <div className={rowClass} {...dragBindings(drag)}>
      {drag.draggable ? (
        <span className="cc-drag-handle cc-space-row__handle" title="拖拽调整顺序" aria-hidden="true">
          ⋮⋮
        </span>
      ) : null}

      <button type="button" className="cc-space-row__main" onClick={onOpen}>
        <span className="cc-space-row__identity">
          <strong className="cc-space-row__name">{spaceName(space.root)}</strong>
          <Badge tone={item.kind === 'dev-space' ? 'ok' : 'neutral'}>{spaceKindLabel(item.kind)}</Badge>
          <span className="cc-space-row__path" title={space.root}>
            <Mono>{space.root}</Mono>
          </span>
        </span>
        <span className="cc-space-row__meta">
          <span className="cc-space-row__metric" title="工作树 / 分支">
            {item.statusData ? `${item.worktreeCount} / ${item.branchCount}` : '—'}
          </span>
          {item.problemCount > 0 ? <Badge tone="bad">异常 {item.problemCount}</Badge> : null}
          {item.statusError ? <Badge tone="bad">读取失败</Badge> : null}
          <span className="cc-space-row__branch">
            {item.statusData?.mainBranch ?? '—'} <Mono>{shortCommit(item.statusData?.mainCommit)}</Mono>
          </span>
          <span className="cc-space-row__modified" title="根目录修改时间">
            {formatModifiedDate(space.modifiedAt)}
          </span>
        </span>
      </button>

      <Menu items={[{ label: '取消登记', onSelect: item.unregister, danger: true }]} />
    </div>
  )
}
