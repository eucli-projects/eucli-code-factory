import * as React from 'react'
import { useCall } from '../backend/BackendProvider.tsx'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { Badge } from '../ui/Badge.tsx'
import type { BadgeTone } from '../ui/Badge.tsx'

/** ConnectionPill 在顶栏显示与 eucli-cfd 的连接状态，点击进入连接设置。 */
export function ConnectionPill(props: { onOpen: () => void }): JSX.Element {
  const call = useCall()
  const ping = usePolling(() => call('server.ping', {}), POLL.connection, 'ping')

  let label = '连接中'
  let tone: BadgeTone = 'neutral'
  let detail = '正在确认服务器连接'

  if (ping.data) {
    label = `已连接 · v${ping.data.version}`
    tone = 'ok'
    detail = `服务器版本 ${ping.data.version}\n接口版本 ${ping.data.apiVersion}\ngit ${ping.data.git}`
  } else if (ping.error) {
    switch (ping.error.code) {
      case 'not-configured':
        label = '未配置'
        tone = 'warn'
        break
      case 'unauthorized':
        label = 'Key 不正确'
        tone = 'bad'
        break
      case 'unreachable':
        label = '连不上'
        tone = 'bad'
        break
      default:
        label = '连接异常'
        tone = 'bad'
    }
    detail = ping.error.message
  }

  return (
    <button type="button" className="cc-pill" title={detail} onClick={props.onOpen}>
      <Badge tone={tone}>{label}</Badge>
      <span className="cc-pill__hint">连接设置</span>
    </button>
  )
}
