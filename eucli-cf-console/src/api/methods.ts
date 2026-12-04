import type { ConnectionView } from './console.ts'
import type {
  FeedbackEntry,
  FeedbackKind,
  FeedbackList,
  FeedbackStatus,
  Guide,
  GuideList,
  GitChanges,
  GitCommitDetail,
  GitFilePair,
  GitFilesResult,
  GitLogPage,
  GitTargetList,
  GitWorktreeStatus,
  OpenedBranch,
  Ping,
  PullRequest,
  PullRequestList,
  PullRequestStatus,
  RefreshedPorts,
  Registration,
  RetiredBranch,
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
  'spaces.init': { params: { source: string; parent: string }; result: Registration }
  'spaces.register': { params: { path: string }; result: Registration }
  'spaces.unregister': { params: SpaceArg; result: Record<string, never> }
  'spaces.status': { params: SpaceArg; result: Status }
  'branches.open': { params: BranchArg; result: OpenedBranch }
  'branches.retire': { params: BranchArg; result: RetiredBranch }
  'branches.refreshPorts': { params: BranchArg; result: RefreshedPorts }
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
  'tasks.list': { params: SpaceArg & { status: 'active' | 'archived' | 'all' }; result: TaskList }
  'tasks.create': { params: SpaceArg & { name: string }; result: Task }
  'tasks.archive': { params: SpaceArg & { task: string }; result: Task }
  'guides.list': { params: None; result: GuideList }
  'guides.get': { params: { name: string }; result: Guide }
  'feedback.list': { params: { status: FeedbackStatus | 'all'; kind?: FeedbackKind }; result: FeedbackList }
  'feedback.update': { params: { id: string; status: FeedbackStatus; note?: string }; result: FeedbackEntry }
  'gitview.targets': { params: SpaceArg; result: GitTargetList }
  'gitview.log': {
    params: SpaceArg & { target?: string; skip?: number; limit?: number }
    result: GitLogPage
  }
  'gitview.commit': { params: SpaceArg & { commit: string }; result: GitCommitDetail }
  'gitview.status': { params: SpaceArg & { target: string }; result: GitWorktreeStatus }
  'gitview.file': {
    params: SpaceArg & {
      side: 'commit' | 'staged' | 'unstaged'
      target?: string
      commit?: string
      path: string
      oldPath?: string
    }
    result: GitFilePair
  }
  'gitview.files': {
    params: SpaceArg & {
      side: 'commit' | 'staged' | 'unstaged'
      target?: string
      commit?: string
      items: { path: string; oldPath?: string }[]
    }
    result: GitFilesResult
  }
  'gitview.changes': { params: SpaceArg & { target: string; since?: number }; result: GitChanges }
}

export type MethodName = keyof Methods
export type Call = <M extends MethodName>(method: M, params: Methods[M]['params']) => Promise<Methods[M]['result']>
