import type { ConnectionView } from './console.ts'
import type {
  FeedbackEntry,
  FeedbackKind,
  FeedbackList,
  FeedbackStatus,
  Guide,
  GuideList,
  Job,
  JobList,
  Ping,
  PullRequest,
  PullRequestList,
  PullRequestStatus,
  Queued,
  QueueStatus,
  Registration,
  Status,
  Task,
  TaskList,
} from './types.ts'

type None = Record<string, never>
type SpaceArg = { space: string }
type BranchArg = { space: string; branch: string }

/** 控制台后台的方法表：与 eucli-code-factory/internal/console/methods.go 逐条一致。 */
export type Methods = {
  'connection.get': { params: None; result: ConnectionView }
  'connection.save': { params: { server: string; key: string }; result: ConnectionView }
  'server.ping': { params: None; result: Ping }
  'spaces.list': { params: None; result: Registration[] }
  'spaces.init': { params: { source: string; parent: string }; result: Job }
  'spaces.register': { params: { path: string }; result: Registration }
  'spaces.unregister': { params: SpaceArg; result: Record<string, never> }
  'spaces.status': { params: SpaceArg; result: Status }
  'branches.open': { params: BranchArg; result: Job }
  'branches.verify': { params: BranchArg; result: Job }
  'branches.retire': { params: BranchArg; result: Job }
  'branches.seed': { params: BranchArg; result: Job }
  'branches.instanceStart': { params: BranchArg & { seed: boolean }; result: Job }
  'branches.instanceStop': { params: BranchArg; result: Job }
  'prs.list': { params: SpaceArg & { status?: PullRequestStatus | 'all'; branch?: string }; result: PullRequestList }
  'prs.create': { params: BranchArg & { title: string; description: string }; result: PullRequest }
  'prs.get': { params: SpaceArg & { prId: string }; result: PullRequest }
  'prs.update': {
    params: SpaceArg & {
      prId: string
      title?: string
      description?: string
      sync?: boolean
      status?: PullRequestStatus
      note?: string
    }
    result: PullRequest
  }
  'queue.status': { params: SpaceArg; result: QueueStatus }
  'queue.add': { params: BranchArg; result: Queued }
  'queue.run': { params: SpaceArg; result: Job }
  'tasks.list': { params: SpaceArg & { status: 'active' | 'archived' | 'all' }; result: TaskList }
  'tasks.create': { params: SpaceArg & { name: string }; result: Task }
  'tasks.archive': { params: SpaceArg & { task: string }; result: Task }
  'jobs.list': { params: { space?: string; state: 'active' | 'done' | 'all'; limit: number }; result: JobList }
  'jobs.get': { params: { job: string }; result: Job }
  'guides.list': { params: None; result: GuideList }
  'guides.get': { params: { name: string }; result: Guide }
  'feedback.list': { params: { status: FeedbackStatus | 'all'; kind?: FeedbackKind }; result: FeedbackList }
  'feedback.update': { params: { id: string; status: FeedbackStatus; note?: string }; result: FeedbackEntry }
}

export type MethodName = keyof Methods
export type Call = <M extends MethodName>(method: M, params: Methods[M]['params']) => Promise<Methods[M]['result']>
