import type { Job } from '../api/types.ts'

export type Tracked = { job: Job; label: string; addedAt: number }

/** succeeded 或 failed。 */
export function isDone(job: Job): boolean {
  return job.state === 'succeeded' || job.state === 'failed'
}

/** 同 id 已存在：替换 job，保留 label 与 addedAt；不存在：追加。 */
export function upsert(list: Tracked[], job: Job, label: string, now: number): Tracked[] {
  const index = list.findIndex(item => item.job.id === job.id)
  if (index < 0) return [...list, { job, label, addedAt: now }]
  const next = list.slice()
  next[index] = { job, label: list[index].label, addedAt: list[index].addedAt }
  return next
}

/** 只替换同 id 的 job。 */
export function update(list: Tracked[], job: Job): Tracked[] {
  const index = list.findIndex(item => item.job.id === job.id)
  if (index < 0) return list
  const next = list.slice()
  next[index] = { ...list[index], job }
  return next
}

/** 移除「已结束且结束时间早于 now - keepDoneMs」的项；结束时间取 job.finished，缺失时用 addedAt。 */
export function prune(list: Tracked[], now: number, keepDoneMs: number): Tracked[] {
  return list.filter(item => {
    if (!isDone(item.job)) return true
    const finishedAt = item.job.finished ? Date.parse(item.job.finished) : Number.NaN
    const endedAt = Number.isNaN(finishedAt) ? item.addedAt : finishedAt
    return now - endedAt < keepDoneMs
  })
}
