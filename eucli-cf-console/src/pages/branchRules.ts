import type { PortAssignment, PullRequest } from '../api/types.ts'

/** openPROf 返回该分支当前处于 open 状态的 PR；没有返回 undefined。 */
export function openPROf(prs: PullRequest[], branch: string): PullRequest | undefined {
  return prs.find(pr => pr.branch === branch && pr.status === 'open')
}

/** formatPorts 把端口列表写成「名字 端口」的紧凑文本，如 `api 20000 · web 20001`；没有端口时返回空串。 */
export function formatPorts(ports: PortAssignment[]): string {
  return ports.map(p => `${p.name} ${p.port}`).join(' · ')
}
