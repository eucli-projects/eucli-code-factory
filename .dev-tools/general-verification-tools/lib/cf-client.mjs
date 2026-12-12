// eucli-cf 命令行与 HTTP 接口的验证助手：隔离配置、JSON 输出解析与带 Key 的请求。
import { runProcess, sanitizedEnv } from './runtime.mjs'

export const API_VERSION = '4'
export const VERSION_HEADER = 'X-Eucli-Api-Version'

/** 真实 CLI 的薄封装：固定 --config，输出始终从隔离配置读取。 */
export function createCfCli({ cf, configPath, cwd }) {
  const base = ['--config', configPath]
  return {
    async run(args, { cwd: runCwd = cwd, allowFailure = false, timeoutMs = 120_000 } = {}) {
      return runProcess(cf, [...base, ...args], {
        cwd: runCwd,
        env: sanitizedEnv(),
        label: `eucli-cf ${args.join(' ')}`,
        allowFailure,
        timeoutMs,
      })
    },
    async json(args, options) {
      const result = await this.run(args, options)
      try {
        return JSON.parse(result.stdout)
      } catch {
        throw new Error(`eucli-cf ${args.join(' ')} 的输出不是 JSON：${result.stdout.trim()}`)
      }
    },
    /** 配置客户端连接；用真实 CLI 验证读写链路。 */
    async configure(server, key) {
      await this.json(['client', 'set', 'server', server])
      await this.json(['client', 'set', 'key', key])
    },
  }
}

/** 创建带鉴权头的 HTTP 调用器；version 可传错误值以验证版本门禁。 */
export function createApi({ base, key, version = API_VERSION }) {
  return async (pathname, { method = 'GET', body } = {}) => {
    const headers = { Authorization: `Bearer ${key}`, [VERSION_HEADER]: version }
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    const response = await fetch(`${base}${pathname}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(30_000),
    })
    const text = await response.text()
    let json
    try {
      json = text ? JSON.parse(text) : undefined
    } catch {
      json = undefined
    }
    return { status: response.status, text, json }
  }
}

/** 把 OpenAPI 的端口数组转成 名称 → 端口。 */
export function portMap(ports) {
  const map = {}
  for (const item of ports || []) map[item.name] = item.port
  return map
}

/** 读取 git 输出；失败时带命令与 stderr。 */
export async function gitOutput(args, { cwd }) {
  const result = await runProcess('git', args, {
    cwd,
    env: sanitizedEnv(),
    label: `git ${args.join(' ')}`,
    timeoutMs: 60_000,
  })
  return result.stdout.trim()
}
