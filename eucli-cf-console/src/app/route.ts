export type SpaceTab = 'branches' | 'prs' | 'git' | 'tasks'

export type Route =
  | { page: 'overview' }
  | { page: 'space'; spaceId: string; tab: SpaceTab }
  | { page: 'feedback' }
  | { page: 'guides' }
  | { page: 'connection' }

/** routeForCommand 把 fast-window 下发的命令映射为页面；不认识的命令返回 undefined。 */
export function routeForCommand(command: string): Route | undefined {
  switch ((command ?? '').trim()) {
    case 'open-console':
      return { page: 'overview' }
    case 'open-connection':
      return { page: 'connection' }
    default:
      return undefined
  }
}
