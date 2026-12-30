export type SpaceTab = 'files' | 'git' | 'branches'

export const SPACE_TABS: readonly SpaceTab[] = ['files', 'git', 'branches']

export const DEFAULT_SPACE_TAB: SpaceTab = 'files'

export type Route =
  | { page: 'overview' }
  | { page: 'space'; spaceId: string; tab: SpaceTab; repo?: string; target?: string }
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
