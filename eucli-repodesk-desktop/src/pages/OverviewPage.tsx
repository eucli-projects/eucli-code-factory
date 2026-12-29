import * as React from 'react'
import {
  DndContext,
  type DragEndEvent,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
} from '@dnd-kit/core'
import {
  SortableContext,
  rectSortingStrategy,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable'
import { DEFAULT_SPACE_TAB, type SpaceTab } from '../app/route.ts'
import type { Registration } from '../api/types.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { Button } from '../ui/Button.tsx'
import { EmptyState } from '../ui/EmptyState.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Segmented } from '../ui/Segmented.tsx'
import { useToast } from '../ui/Toast.tsx'
import { RegisterSpaceDialog } from './dialogs/RegisterSpaceDialog.tsx'
import { SpaceIconDialog } from './dialogs/SpaceIconDialog.tsx'
import {
  type OverviewPrefs,
  type OverviewSortBy,
  type OverviewViewMode,
  canDragReorder,
  computeReorderedIds,
  filterAndSortSpaces,
  shouldSuppressClickAfterDrag,
} from './overview/overviewModel.ts'
import { loadOverviewPrefs, saveOverviewPrefs } from './overview/overviewPrefs.ts'
import { SpaceCard } from './overview/SpaceCard.tsx'
import { SpaceRow } from './overview/SpaceRow.tsx'

export type OverviewPageProps = {
  onOpenSpace: (spaceId: string, tab: SpaceTab, target?: string) => void
  searchQuery: string
  onClearSearch: () => void
}

type PendingOrder = {
  list: Registration[]
  baseRef: Registration[] | undefined
}

const VIEW_OPTIONS: { value: OverviewViewMode; label: string }[] = [
  { value: 'card', label: '卡片' },
  { value: 'list', label: '列表' },
]

const SORT_OPTIONS: { value: OverviewSortBy; label: string }[] = [
  { value: 'custom', label: '自定义' },
  { value: 'modified', label: '修改日期' },
  { value: 'name', label: '名称' },
]

/** OverviewPage 列出全部已登记的开发空间与普通本地 Git 仓库：支持搜索过滤、卡片/列表切换、正交排序与 @dnd-kit 拖拽重排。 */
export function OverviewPage(props: OverviewPageProps): JSX.Element {
  const { onOpenSpace, searchQuery, onClearSearch } = props
  const call = useCall()
  const toast = useToast()

  const spaces = usePolling(() => call('spaces.list', {}), POLL.overview, 'spaces')
  const [refreshSeq, setRefreshSeq] = React.useState(0)
  const [registerOpen, setRegisterOpen] = React.useState(false)
  const [editingIconSpace, setEditingIconSpace] = React.useState<Registration | undefined>(undefined)
  const [prefs, setPrefs] = React.useState<OverviewPrefs>(() => loadOverviewPrefs())
  const [pendingOrder, setPendingOrder] = React.useState<PendingOrder | undefined>(undefined)
  const lastDragEndAtRef = React.useRef(0)

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  const updatePrefs = React.useCallback((patch: Partial<OverviewPrefs>) => {
    setPrefs(current => {
      const next = { ...current, ...patch }
      saveOverviewPrefs(next)
      return next
    })
  }, [])

  const onRegistered = React.useCallback(() => {
    setPendingOrder(undefined)
    spaces.refresh()
    setRefreshSeq(n => n + 1)
  }, [spaces])

  const handleManualRefresh = React.useCallback(() => {
    spaces.refresh()
    setRefreshSeq(n => n + 1)
  }, [spaces])

  // 仅在轮询尚未拿到最新数组引用前短暂展示乐观顺序，一旦服务端新快照到达立刻交还唯一事实源。
  const activeOptimistic = pendingOrder && pendingOrder.baseRef === spaces.data ? pendingOrder.list : undefined
  const sourceList = activeOptimistic ?? spaces.data ?? []
  const visibleList = React.useMemo(
    () => filterAndSortSpaces(sourceList, searchQuery, prefs.sortBy, prefs.sortOrder),
    [prefs.sortBy, prefs.sortOrder, searchQuery, sourceList],
  )
  const visibleIds = React.useMemo(() => visibleList.map(item => item.id), [visibleList])
  const draggable = canDragReorder(searchQuery, prefs.sortBy)

  const reorder = React.useCallback(
    async (fromId: string, toId: string) => {
      const nextServerIds = computeReorderedIds(visibleIds, fromId, toId, prefs.sortOrder)
      if (!nextServerIds) return
      const byId = new Map<string, Registration>(sourceList.map(item => [item.id, item]))
      const nextList = nextServerIds.map(id => byId.get(id)).filter((item): item is Registration => Boolean(item))
      const snapshotRef = spaces.data
      setPendingOrder({ list: nextList, baseRef: snapshotRef })
      try {
        const persisted = await call('spaces.reorder', { ids: nextServerIds })
        setPendingOrder({ list: persisted, baseRef: snapshotRef })
        spaces.refresh()
      } catch (error) {
        setPendingOrder(undefined)
        toast.error(error, '保存排序失败')
      }
    },
    [call, prefs.sortOrder, sourceList, spaces, toast, visibleIds],
  )

  const handleDragEnd = React.useCallback(
    (event: DragEndEvent) => {
      lastDragEndAtRef.current = Date.now()
      const { active, over } = event
      if (!over || active.id === over.id) return
      void reorder(String(active.id), String(over.id))
    },
    [reorder],
  )

  const handleDragCancel = React.useCallback(() => {
    lastDragEndAtRef.current = Date.now()
  }, [])

  const openSpace = React.useCallback(
    (spaceId: string) => {
      if (shouldSuppressClickAfterDrag(Date.now(), lastDragEndAtRef.current)) return
      onOpenSpace(spaceId, DEFAULT_SPACE_TAB)
    },
    [onOpenSpace],
  )

  const isFiltering = searchQuery.trim() !== ''
  const strategy = prefs.viewMode === 'list' ? verticalListSortingStrategy : rectSortingStrategy

  return (
    <section className="cc-page cc-page--wide">
      <header className="cc-page__header">
        <div className="cc-overview__heading">
          <h1 className="cc-page__title">仓库与开发空间</h1>
          {sourceList.length > 0 ? (
            <span className="cc-toolbar__meta">
              {isFiltering ? `${visibleList.length} / ${sourceList.length}` : `${sourceList.length} 项`}
            </span>
          ) : null}
        </div>
        <div className="cc-page__actions cc-overview__actions">
          <Segmented
            ariaLabel="视图模式"
            options={VIEW_OPTIONS}
            value={prefs.viewMode}
            onChange={value => updatePrefs({ viewMode: value as OverviewViewMode })}
          />
          <Segmented
            ariaLabel="排序依据"
            options={SORT_OPTIONS}
            value={prefs.sortBy}
            onChange={value => updatePrefs({ sortBy: value as OverviewSortBy })}
          />
          <Button
            className="cc-sort-dir-btn"
            aria-label={prefs.sortOrder === 'asc' ? '当前正序，点击切换倒序' : '当前倒序，点击切换正序'}
            title={prefs.sortOrder === 'asc' ? '切换为倒序' : '切换为正序'}
            onClick={() => updatePrefs({ sortOrder: prefs.sortOrder === 'asc' ? 'desc' : 'asc' })}
          >
            {prefs.sortOrder === 'asc' ? '正序 ↑' : '倒序 ↓'}
          </Button>
          <Button variant="secondary" onClick={handleManualRefresh} title="立即刷新仓库列表与状态">
            刷新
          </Button>
          <Button variant="primary" onClick={() => setRegisterOpen(true)}>
            登记仓库 / 目录
          </Button>
        </div>
      </header>

      {spaces.error ? <ErrorBanner error={spaces.error} onRetry={spaces.refresh} /> : null}

      <div className="cc-overview__body">
        {spaces.loading && !activeOptimistic ? (
          <Loading />
        ) : sourceList.length === 0 ? (
          <EmptyState
            title="还没有登记的仓库或目录"
            detail="登记一个 xxx-dev-space 多分支目录、本地 Git 仓库或任意普通本地文件夹，即可只读浏览目录文件与 Git 历史"
            action={
              <Button variant="primary" onClick={() => setRegisterOpen(true)}>
                登记仓库 / 目录
              </Button>
            }
          />
        ) : visibleList.length === 0 ? (
          <EmptyState
            title="没有匹配的仓库或开发空间"
            detail={`未找到包含「${searchQuery.trim()}」的仓库名称或路径`}
            action={<Button onClick={onClearSearch}>清空搜索</Button>}
          />
        ) : (
          <DndContext
            sensors={sensors}
            collisionDetection={closestCenter}
            onDragEnd={handleDragEnd}
            onDragCancel={handleDragCancel}
          >
            <SortableContext items={visibleIds} strategy={strategy}>
              {prefs.viewMode === 'list' ? (
                <div className="cc-space-list">
                  {visibleList.map(space => (
                    <SpaceRow
                      key={space.id}
                      space={space}
                      draggable={draggable}
                      refreshSeq={refreshSeq}
                      onOpen={() => openSpace(space.id)}
                      onChanged={onRegistered}
                      onEditIcon={() => setEditingIconSpace(space)}
                    />
                  ))}
                </div>
              ) : (
                <div className="cc-cards">
                  {visibleList.map(space => (
                    <SpaceCard
                      key={space.id}
                      space={space}
                      draggable={draggable}
                      refreshSeq={refreshSeq}
                      onOpen={() => openSpace(space.id)}
                      onChanged={onRegistered}
                      onEditIcon={() => setEditingIconSpace(space)}
                    />
                  ))}
                </div>
              )}
            </SortableContext>
          </DndContext>
        )}
      </div>

      {registerOpen ? (
        <RegisterSpaceDialog onClose={() => setRegisterOpen(false)} onRegistered={onRegistered} />
      ) : null}
      {editingIconSpace ? (
        <SpaceIconDialog
          key={editingIconSpace.id}
          space={editingIconSpace}
          onClose={() => setEditingIconSpace(undefined)}
          onSaved={onRegistered}
        />
      ) : null}
    </section>
  )
}
