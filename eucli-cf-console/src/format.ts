import type { FeedbackKind, FeedbackStatus, JobKind, JobState, PullRequestStatus } from './api/types.ts'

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

/** 时长文案：毫秒 / 秒 / 分秒 / 时分。 */
export function formatDuration(ms: number): string {
  if (ms < 1000) return `${Math.max(0, Math.round(ms))}毫秒`
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}秒`
  if (ms < 3_600_000) {
    const total = Math.floor(ms / 1000)
    return `${Math.floor(total / 60)}分${pad(total % 60)}秒`
  }
  const minutes = Math.floor(ms / 60_000)
  return `${Math.floor(minutes / 60)}时${pad(minutes % 60)}分`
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

const JOB_KIND_LABELS: Record<JobKind, string> = {
  init: '创建开发空间',
  open: '开分支',
  'data-seed': '生成基线数据',
  'instance-start': '启动调试实例',
  'instance-stop': '停止调试实例',
  verify: '自测',
  retire: '退役分支',
  round: '合并一轮',
}

export function jobKindLabel(kind: JobKind): string {
  return JOB_KIND_LABELS[kind] ?? String(kind)
}

const JOB_STATE_LABELS: Record<JobState, string> = {
  queued: '排队中',
  running: '运行中',
  succeeded: '成功',
  failed: '失败',
}

export function jobStateLabel(state: JobState): string {
  return JOB_STATE_LABELS[state] ?? String(state)
}

export function jobStateTone(state: JobState): 'neutral' | 'run' | 'ok' | 'bad' {
  switch (state) {
    case 'running':
      return 'run'
    case 'succeeded':
      return 'ok'
    case 'failed':
      return 'bad'
    default:
      return 'neutral'
  }
}

const FEEDBACK_KIND_LABELS: Record<FeedbackKind, string> = {
  pain: '卡手',
  bug: '缺陷',
  idea: '想法',
  doc: '文档',
}

export function feedbackKindLabel(kind: FeedbackKind): string {
  return FEEDBACK_KIND_LABELS[kind] ?? String(kind)
}

const FEEDBACK_STATUS_LABELS: Record<FeedbackStatus, string> = {
  open: '待处理',
  resolved: '已解决',
  dismissed: '已驳回',
}

export function feedbackStatusLabel(status: FeedbackStatus): string {
  return FEEDBACK_STATUS_LABELS[status] ?? String(status)
}

const PR_STATUS_LABELS: Record<PullRequestStatus, string> = {
  open: '待处理',
  merged: '已合并',
  closed: '已关闭',
}

/** PR 状态文案。 */
export function prStatusLabel(status: PullRequestStatus): string {
  return PR_STATUS_LABELS[status] ?? String(status)
}

/** PR 状态对应的徽标色调：待处理提醒、已合并成功、已关闭中性。 */
export function prStatusTone(status: PullRequestStatus): 'warn' | 'ok' | 'neutral' {
  switch (status) {
    case 'open':
      return 'warn'
    case 'merged':
      return 'ok'
    default:
      return 'neutral'
  }
}
