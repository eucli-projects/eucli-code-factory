import type {
  BranchStatus,
  Job,
  JobKind,
  PullRequest,
  QueueItem,
  QueueStatus,
  Rejection,
} from '../api/types.ts'

/** 分支类作业：同一分支上这些作业互斥，同时最多一个。 */
const BRANCH_JOB_KINDS: readonly JobKind[] = [
  'open',
  'data-seed',
  'instance-start',
  'instance-stop',
  'verify',
  'retire',
]

/** busyJob 返回该分支上正在进行的作业（同一分支的分支类作业互斥，最多一个）；没有返回 undefined。 */
export function busyJob(activeJobs: Job[], branch: string): Job | undefined {
  return activeJobs.find(job => job.target === branch && BRANCH_JOB_KINDS.includes(job.kind))
}

/** queueEntry 返回该分支在队列中的位置（从 1 起）与排队项；不在队列返回 undefined。 */
export function queueEntry(queue: QueueStatus, branch: string): { position: number; item: QueueItem } | undefined {
  const index = queue.items.findIndex(item => item.branch === branch)
  if (index < 0) return undefined
  return { position: index + 1, item: queue.items[index] }
}

/** lastRejection 返回该分支最近一次退回结果。 */
export function lastRejection(queue: QueueStatus, branch: string): Rejection | undefined {
  return queue.rejections.find(rejection => rejection.branch === branch)
}

/** canEnqueue 是否显示「排队」为可用：不忙、不在队列、最近自测为 passed。 */
export function canEnqueue(b: BranchStatus, busy: Job | undefined, queued: boolean): boolean {
  if (busy) return false
  if (queued) return false
  return b.lastVerify?.result === 'passed'
}

/** openPROf 返回该分支当前处于 open 状态的 PR；没有返回 undefined。 */
export function openPROf(prs: PullRequest[], branch: string): PullRequest | undefined {
  return prs.find(pr => pr.branch === branch && pr.status === 'open')
}

/** canCreatePR 是否允许提交 PR：不忙、尚无 open PR、且最近自测为 passed。 */
export function canCreatePR(b: BranchStatus, busy: Job | undefined, openPR: PullRequest | undefined): boolean {
  if (busy) return false
  if (openPR) return false
  return b.lastVerify?.result === 'passed'
}
