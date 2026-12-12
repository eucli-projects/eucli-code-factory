// 浏览器直连适配层的开发端点：由 Vite 的只读端点提供控制台后台地址与会话令牌。
// 仅在 EUCLI_CF_CONSOLE_BROWSER_DIRECT=1 的 serve 模式下被别名加载。

export type BrowserDirectEndpoint = {
  url: string
  token: string
  dataDir: string
}

let cached: BrowserDirectEndpoint | undefined

function parseEndpoint(value: unknown): BrowserDirectEndpoint {
  if (!value || typeof value !== 'object') throw new Error('开发端点返回的不是对象')
  const record = value as Record<string, unknown>
  const url = typeof record.url === 'string' ? record.url.trim() : ''
  const token = typeof record.token === 'string' ? record.token.trim() : ''
  const dataDir = typeof record.dataDir === 'string' ? record.dataDir.trim() : ''
  if (!url.startsWith('ws://127.0.0.1:')) throw new Error(`开发端点地址必须是本机 websocket：${url || '<空>'}`)
  if (!token) throw new Error('开发端点缺少会话令牌')
  return { url, token, dataDir }
}

/** 读取开发端点；同一页面生命周期内缓存成功结果。 */
export async function loadBrowserDirectEndpoint(force = false): Promise<BrowserDirectEndpoint> {
  if (!force && cached) return cached
  const response = await fetch('/__eucli_cf_console_dev_endpoint', {
    cache: 'no-store',
    headers: { Accept: 'application/json' },
  })
  const text = await response.text()
  if (!response.ok) {
    throw new Error(`开发端点不可用（HTTP ${response.status}）：${text || '<空>'}`)
  }
  let payload: unknown
  try {
    payload = JSON.parse(text)
  } catch {
    throw new Error(`开发端点返回的不是 JSON：${text}`)
  }
  cached = parseEndpoint(payload)
  return cached
}
