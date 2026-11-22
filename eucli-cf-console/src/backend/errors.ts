export type ErrorCode =
  | 'bad-params'
  | 'unknown-method'
  | 'not-configured'
  | 'unreachable'
  | 'unauthorized'
  | 'server-error'
  | 'internal'
  | 'transport' // 本机 websocket 层的失败：连接断开、超时、握手失败

const CODES: readonly string[] = [
  'bad-params',
  'unknown-method',
  'not-configured',
  'unreachable',
  'unauthorized',
  'server-error',
  'internal',
  'transport',
]

/** 把任意字符串归一为 ErrorCode；不认识的一律当作 internal。 */
export function isErrorCode(value: string): value is ErrorCode {
  return CODES.includes(value)
}

export class BackendError extends Error {
  readonly code: ErrorCode

  constructor(code: ErrorCode, message: string) {
    super(message)
    this.code = code
    this.name = 'BackendError'
  }
}

/** toBackendError 把任意异常转为 BackendError；不是 BackendError 的一律视为 transport。 */
export function toBackendError(error: unknown): BackendError {
  if (error instanceof BackendError) return error
  const message = error instanceof Error ? error.message : String(error ?? '')
  return new BackendError('transport', message || '后台请求失败')
}

const TITLES: Record<ErrorCode, string> = {
  'not-configured': '还没有配置服务器连接',
  unreachable: '连不上 eucli-cfd',
  unauthorized: 'Key 不正确',
  'server-error': '服务器拒绝了请求',
  'bad-params': '请求参数不正确',
  'unknown-method': '控制台后台不认识这个请求',
  internal: '控制台后台内部错误',
  transport: '和控制台后台的连接出了问题',
}

/** explainError 给人看的标题与说明（标题固定文案，说明为错误原文）。 */
export function explainError(error: BackendError): { title: string; detail: string } {
  const detail = error.message
  if (error.code === 'unreachable') {
    return {
      title: TITLES.unreachable,
      detail: `${detail}\n请确认 eucli-cfd 已在 fast-window 中启动，并检查地址与端口。`,
    }
  }
  if (error.code === 'unauthorized') {
    return {
      title: TITLES.unauthorized,
      detail: `${detail}\n请到 fast-window 中 eucli-cfd 的连接信息里复制 Key，在连接设置中重新保存。`,
    }
  }
  return { title: TITLES[error.code], detail }
}
