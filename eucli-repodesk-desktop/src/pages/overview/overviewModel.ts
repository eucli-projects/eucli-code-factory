import type { Registration } from '../../api/types.ts'
import { spaceName } from '../../format.ts'

export type OverviewViewMode = 'card' | 'list'
export type OverviewSortBy = 'custom' | 'modified' | 'name'
export type OverviewSortOrder = 'asc' | 'desc'

export type OverviewPrefs = {
  viewMode: OverviewViewMode
  sortBy: OverviewSortBy
  sortOrder: OverviewSortOrder
}

export const DEFAULT_OVERVIEW_PREFS: OverviewPrefs = {
  viewMode: 'card',
  sortBy: 'custom',
  sortOrder: 'asc',
}

function isViewMode(value: unknown): value is OverviewViewMode {
  return value === 'card' || value === 'list'
}

function isSortBy(value: unknown): value is OverviewSortBy {
  return value === 'custom' || value === 'modified' || value === 'name'
}

function isSortOrder(value: unknown): value is OverviewSortOrder {
  return value === 'asc' || value === 'desc'
}

/** 读旧写新式宽容解析总览偏好：缺省或非法字段逐项回落默认，不因局部损坏整份归零。 */
export function parseOverviewPrefs(raw: string | null): OverviewPrefs {
  if (!raw) return { ...DEFAULT_OVERVIEW_PREFS }
  try {
    const parsed = JSON.parse(raw) as Record<string, unknown>
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { ...DEFAULT_OVERVIEW_PREFS }
    }
    return {
      viewMode: isViewMode(parsed.viewMode) ? parsed.viewMode : DEFAULT_OVERVIEW_PREFS.viewMode,
      sortBy: isSortBy(parsed.sortBy) ? parsed.sortBy : DEFAULT_OVERVIEW_PREFS.sortBy,
      sortOrder: isSortOrder(parsed.sortOrder) ? parsed.sortOrder : DEFAULT_OVERVIEW_PREFS.sortOrder,
    }
  } catch {
    return { ...DEFAULT_OVERVIEW_PREFS }
  }
}

export function serializeOverviewPrefs(prefs: OverviewPrefs): string {
  return JSON.stringify(prefs)
}

function compareNames(a: Registration, b: Registration): number {
  const byName = spaceName(a.root).localeCompare(spaceName(b.root), undefined, {
    sensitivity: 'base',
    numeric: true,
  })
  if (byName !== 0) return byName
  const byRoot = a.root.localeCompare(b.root, undefined, { sensitivity: 'base', numeric: true })
  if (byRoot !== 0) return byRoot
  return a.id.localeCompare(b.id)
}

/** 按搜索词过滤，再按「排序依据 × 正倒序」两个正交维度排序；不修改原数组。 */
export function filterAndSortSpaces(
  spaces: readonly Registration[],
  query: string,
  sortBy: OverviewSortBy,
  sortOrder: OverviewSortOrder,
): Registration[] {
  const needle = query.trim().toLowerCase()
  const filtered = needle
    ? spaces.filter(item => {
        const name = spaceName(item.root).toLowerCase()
        return name.includes(needle) || item.root.toLowerCase().includes(needle)
      })
    : [...spaces]

  if (sortBy === 'custom') {
    return sortOrder === 'desc' ? filtered.reverse() : filtered
  }

  const direction = sortOrder === 'asc' ? 1 : -1
  if (sortBy === 'name') {
    return filtered.sort((a, b) => compareNames(a, b) * direction)
  }

  return filtered.sort((a, b) => {
    const aHas = typeof a.modifiedAt === 'number' && a.modifiedAt > 0
    const bHas = typeof b.modifiedAt === 'number' && b.modifiedAt > 0
    if (aHas && !bHas) return -1
    if (!aHas && bHas) return 1
    if (aHas && bHas && a.modifiedAt !== b.modifiedAt) {
      return ((a.modifiedAt as number) - (b.modifiedAt as number)) * direction
    }
    return compareNames(a, b) * direction
  })
}

/** 只有在「自定义排序」且未筛选时允许拖拽重排。 */
export function canDragReorder(query: string, sortBy: OverviewSortBy): boolean {
  return sortBy === 'custom' && query.trim() === ''
}

/**
 * 将当前可见列表中 fromId 拖到 toId 所在槽位，并折算回服务端应持久化的正序 ID 列表。
 * 无效拖拽或位置不变时返回 null。
 */
export function computeReorderedIds(
  visibleIds: readonly string[],
  fromId: string,
  toId: string,
  sortOrder: OverviewSortOrder,
): string[] | null {
  if (fromId === toId) return null
  const fromIndex = visibleIds.indexOf(fromId)
  const toIndex = visibleIds.indexOf(toId)
  if (fromIndex === -1 || toIndex === -1) return null

  const nextVisible = [...visibleIds]
  const [moved] = nextVisible.splice(fromIndex, 1)
  nextVisible.splice(toIndex, 0, moved)
  return sortOrder === 'desc' ? nextVisible.reverse() : nextVisible
}

export const DRAG_CLICK_SUPPRESS_MS = 250

/** 拖拽刚松手时浏览器可能补发一次合成 click，短窗口内屏蔽以避免误进仓库详情。 */
export function shouldSuppressClickAfterDrag(now: number, lastDragEndAt: number): boolean {
  return lastDragEndAt > 0 && now - lastDragEndAt < DRAG_CLICK_SUPPRESS_MS
}

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

/** 格式化目录修改时间（Unix 毫秒 → YYYY-MM-DD HH:mm）；缺失返回 '—'。 */
export function formatModifiedDate(ms: number | undefined): string {
  if (typeof ms !== 'number' || !Number.isFinite(ms) || ms <= 0) return '—'
  const date = new Date(ms)
  if (Number.isNaN(date.getTime())) return '—'
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}`
}
