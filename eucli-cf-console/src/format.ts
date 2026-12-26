import type { SpaceKind } from './api/types.ts'

function pad(value: number, width = 2): string {
  return String(value).padStart(width, '0')
}

/** 本地时间 'MM-DD HH:mm:ss'；undefined 或非法返回 '—'。 */
export function formatTime(iso: string | undefined): string {
  if (!iso) return '—'
  const time = new Date(iso)
  if (Number.isNaN(time.getTime())) return '—'
  return `${pad(time.getMonth() + 1)}-${pad(time.getDate())} ${pad(time.getHours())}:${pad(time.getMinutes())}:${pad(time.getSeconds())}`
}

/** 提交号前 7 位；空返回 '—'。 */
export function shortCommit(sha: string | undefined): string {
  const value = (sha ?? '').trim()
  if (!value) return '—'
  return value.slice(0, 7)
}

/** 路径最后一段（兼容 \ 与 /，忽略末尾分隔符）。 */
export function spaceName(root: string): string {
  const parts = (root ?? '').split(/[\\/]+/).filter(part => part !== '')
  return parts.length > 0 ? parts[parts.length - 1] : (root ?? '')
}

const SPACE_KIND_LABELS: Record<SpaceKind, string> = {
  'dev-space': '开发空间',
  repo: 'Git 仓库',
}

/** 仓库形态展示文案。 */
export function spaceKindLabel(kind: SpaceKind | undefined): string {
  if (!kind) return '未探测'
  return SPACE_KIND_LABELS[kind] ?? String(kind)
}
