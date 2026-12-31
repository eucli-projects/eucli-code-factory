import * as React from 'react'
import { useSortable } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import type { Registration, RepoStatus, SpaceKind, Status } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import type { BackendError } from '../../backend/errors.ts'
import { POLL, usePolling } from '../../hooks/usePolling.ts'
import { useConfirm } from '../../ui/Confirm.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type SpaceItemProps = {
  space: Registration
  draggable: boolean
  refreshSeq: number
  onOpen: () => void
  onChanged: () => void
  onEditIcon: () => void
}

export type SpaceItemState = {
  statusData: Status | undefined
  statusError: BackendError | undefined
  refreshStatus: () => void
  kind: SpaceKind | undefined
  repos: RepoStatus[]
  repoCount: number
  worktreeCount: number
  branchCount: number
  problemCount: number
  openFolder: () => Promise<void>
  unregister: () => Promise<void>
}

export type SortableItemBinding = {
  setNodeRef: (node: HTMLElement | null) => void
  style: React.CSSProperties | undefined
  isDragging: boolean
  interactionProps: React.HTMLAttributes<HTMLElement>
}

/** 卡片与列表行共用的单条目状态轮询与取消登记动作，消除双视图逻辑重复。 */
export function useSpaceItemState(
  space: Registration,
  onChanged: () => void,
  refreshSeq = 0,
): SpaceItemState {
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()

  const status = usePolling(
    () => call('spaces.status', { space: space.id }),
    POLL.overview,
    'status:' + space.id,
    refreshSeq,
  )

  const openFolder = React.useCallback(async () => {
    try {
      await call('spaces.openFolder', { space: space.id })
    } catch (error) {
      toast.error(error, '打开文件夹失败')
    }
  }, [call, space.id, toast])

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

  const repos = status.data?.repos ?? []
  const allBranches = repos.length > 0 ? repos.flatMap(repo => repo.branches) : (status.data?.branches ?? [])
  const repoCount = status.data ? repos.length : (space.repoCount ?? (space.kind === 'repo' ? 1 : 0))
  return {
    statusData: status.data,
    statusError: status.error,
    refreshStatus: status.refresh,
    kind: status.data?.kind ?? space.kind,
    repos,
    repoCount,
    worktreeCount: allBranches.filter(item => item.checkedOut).length,
    branchCount: allBranches.length,
    problemCount: status.data?.problems.length ?? 0,
    openFolder,
    unregister,
  }
}

/** 封装 @dnd-kit/sortable 与整卡/整行点击、键盘回车打开的统一交互绑定。 */
export function useSortableSpaceItem(
  id: string,
  draggable: boolean,
  onOpen: () => void,
): SortableItemBinding {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id,
    disabled: !draggable,
  })

  const style: React.CSSProperties | undefined =
    transform || transition
      ? {
          transform: CSS.Transform.toString(transform),
          transition,
        }
      : undefined

  const dndKeyDown = listeners?.onKeyDown as React.KeyboardEventHandler<HTMLElement> | undefined
  const onKeyDown: React.KeyboardEventHandler<HTMLElement> = event => {
    dndKeyDown?.(event)
    if (event.defaultPrevented) return
    if (event.target !== event.currentTarget) return
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault()
      onOpen()
    }
  }

  return {
    setNodeRef,
    style,
    isDragging,
    interactionProps: {
      role: 'button',
      tabIndex: 0,
      ...(draggable ? attributes : {}),
      ...(draggable ? listeners : {}),
      onClick: onOpen,
      onKeyDown,
    },
  }
}

/** 阻断内部菜单、报错按钮等子控件向整卡/整行冒泡，避免误触打开或触发拖拽。 */
export const STOP_ITEM_BUBBLE: Pick<React.HTMLAttributes<HTMLElement>, 'onClick' | 'onPointerDown' | 'onKeyDown'> = {
  onClick: event => event.stopPropagation(),
  onPointerDown: event => event.stopPropagation(),
  onKeyDown: event => event.stopPropagation(),
}

/** 汇总多仓库目录的子仓库预览文案（卡片与列表共用）。 */
export function formatRepoPreview(repos: RepoStatus[], repoCount: number, maxItems: number, sep: string): string {
  if (repos.length > 0) {
    const head = repos
      .slice(0, maxItems)
      .map(repo => repo.name)
      .join(sep)
    return repos.length > maxItems ? `${head} 等 ${repos.length} 个` : head
  }
  return repoCount > 0 ? `共 ${repoCount} 个子仓库` : '—'
}

/** 拼接卡片/列表行通用状态类名。 */
export function itemClassName(base: string, bad: boolean, draggable: boolean, isDragging: boolean): string {
  const parts = [base]
  if (bad) parts.push(`${base}--bad`)
  if (draggable) parts.push('cc-space-item--draggable')
  if (isDragging) parts.push('cc-space-item--dragging')
  return parts.join(' ')
}
