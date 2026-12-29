import * as React from 'react'
import type { Registration, SpaceKind, Status } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import type { BackendError } from '../../backend/errors.ts'
import { POLL, usePolling } from '../../hooks/usePolling.ts'
import { useConfirm } from '../../ui/Confirm.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type SpaceItemDragProps = {
  draggable: boolean
  dragging: boolean
  dragOver: boolean
  onDragStart: () => void
  onDragOver: (event: React.DragEvent) => void
  onDrop: (event: React.DragEvent) => void
  onDragEnd: () => void
}

export type SpaceItemProps = {
  space: Registration
  onOpen: () => void
  onChanged: () => void
  drag: SpaceItemDragProps
}

export type SpaceItemState = {
  statusData: Status | undefined
  statusError: BackendError | undefined
  refreshStatus: () => void
  kind: SpaceKind | undefined
  worktreeCount: number
  branchCount: number
  problemCount: number
  unregister: () => Promise<void>
}

/** 卡片与列表行共用的单条目状态轮询与取消登记动作，消除双视图逻辑重复。 */
export function useSpaceItemState(space: Registration, onChanged: () => void): SpaceItemState {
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
  return {
    statusData: status.data,
    statusError: status.error,
    refreshStatus: status.refresh,
    kind: status.data?.kind ?? space.kind,
    worktreeCount: branches.filter(item => item.checkedOut).length,
    branchCount: branches.length,
    problemCount: status.data?.problems.length ?? 0,
    unregister,
  }
}

/** 构造拖拽所需的 DOM 属性对象；不可拖拽时返回空绑定。 */
export function dragBindings(drag: SpaceItemDragProps): Partial<React.HTMLAttributes<HTMLElement>> {
  if (!drag.draggable) return {}
  return {
    draggable: true,
    onDragStart: drag.onDragStart,
    onDragOver: drag.onDragOver,
    onDrop: drag.onDrop,
    onDragEnd: drag.onDragEnd,
  }
}

/** 拼接卡片/列表行通用状态类名。 */
export function itemClassName(base: string, bad: boolean, drag: SpaceItemDragProps): string {
  const parts = [base]
  if (bad) parts.push(`${base}--bad`)
  if (drag.dragging) parts.push('cc-space-item--dragging')
  if (drag.dragOver) parts.push('cc-space-item--drag-over')
  return parts.join(' ')
}
