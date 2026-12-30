// 隔离 eucli-rdd 栈的共用启动逻辑：复制租约内二进制、setup、常驻 serve、等待鉴权就绪。
// verify-inst-server 与 verify-console-light 共用同一份实现，避免两套启动口径漂移。
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { readJsonIfExists, runProcess, sanitizedEnv, spawnLogged, tailFile } from './runtime.mjs'
import { isPortOpen, terminateProcessTree } from './process-probe.mjs'

const API_VERSION = '6'
const VERSION_HEADER = 'X-Eucli-Api-Version'

/** 租约内需要的全部可执行文件；缺失时立即失败。 */
const BINARY_NAMES = {
  eucliRdd: 'eucli-rdd',
  eucliRd: 'eucli-rd',
  testdata: 'eucli-rd-testdata',
  gitview: 'eucli-rdd-gitview',
  consoleBackend: 'eucli-repodesk-backend',
}

/** 把构建产物复制到租约 bin，返回租约内路径表。 */
export function prepareIsolatedBinaries({ tempDir, sourceDir }) {
  if (!sourceDir) throw new Error('缺少构建产物目录：run.mjs 必须通过 --var binDir 注入')
  const suffix = process.platform === 'win32' ? '.exe' : ''
  const binDir = path.join(tempDir, 'bin')
  fs.mkdirSync(binDir, { recursive: true })
  const paths = { binDir }
  for (const [key, name] of Object.entries(BINARY_NAMES)) {
    const source = path.join(sourceDir, `${name}${suffix}`)
    if (!fs.existsSync(source)) throw new Error(`缺少构建产物：${source}；请先运行 run.mjs 完成构建`)
    const target = path.join(binDir, `${name}${suffix}`)
    fs.copyFileSync(source, target)
    paths[key] = target
  }
  return paths
}

/** 读取服务画像：端口与 Key 的唯一运行时权威。 */
export function readServiceProfile(serverData) {
  const file = path.join(serverData, 'service-profile.json')
  const profile = readJsonIfExists(file)
  if (!profile) throw new Error(`服务画像没有落盘：${file}`)
  return { profile, file }
}

/** 执行显式 setup，并核对服务画像。 */
export async function setupServer({ cfd, serverData, apiPort, repoRoot }) {
  const listen = `127.0.0.1:${apiPort}`
  const result = await runProcess(cfd, ['setup', '--data', serverData, '--listen', listen], {
    cwd: repoRoot,
    env: sanitizedEnv(),
    label: 'eucli-rdd setup',
    timeoutMs: 30_000,
  })
  const payload = JSON.parse(result.stdout)
  if (payload.status !== 'ok') throw new Error(`eucli-rdd setup 未成功：${result.stdout}`)
  if (!/^[0-9a-f]{64}$/.test(String(payload.key || ''))) throw new Error('eucli-rdd setup 没有返回合法 Key')
  if (payload.server !== `http://${listen}`) throw new Error(`setup 返回的地址不符：${payload.server}`)
  const { profile } = readServiceProfile(serverData)
  if (profile.port !== apiPort) throw new Error(`服务画像端口 ${profile.port} 与租约端口 ${apiPort} 不一致`)
  if (profile.key !== payload.key) throw new Error('服务画像 Key 与 setup 返回不一致')
  return profile
}

/** 常驻 serve，stdout/stderr 写入租约日志。 */
export function serveServer({ cfd, serverData, logsDir, repoRoot, logName = 'eucli-rdd.log' }) {
  const logPath = path.join(logsDir, logName)
  const child = spawnLogged(cfd, ['serve', '--data', serverData], {
    cwd: repoRoot,
    env: sanitizedEnv(),
    logPath,
    label: 'eucli-rdd serve',
  })
  return { child, logPath }
}

const PING_PROBE_TIMEOUT_MS = 2000

/** 用真实 Key 轮询 /v1/ping，直到服务器可用。 */
export async function waitForServer({
  apiPort,
  key,
  timeoutMs = 30_000,
  probeTimeoutMs = PING_PROBE_TIMEOUT_MS,
  logPath = '',
}) {
  const base = `http://127.0.0.1:${apiPort}`
  const deadline = Date.now() + timeoutMs
  let lastError = ''
  while (Date.now() < deadline) {
    try {
      const response = await fetch(`${base}/v1/ping`, {
        headers: { Authorization: `Bearer ${key}`, [VERSION_HEADER]: API_VERSION },
        signal: AbortSignal.timeout(probeTimeoutMs),
      })
      if (response.ok) return await response.json()
      lastError = `HTTP ${response.status}`
    } catch (error) {
      lastError = error.message
    }
    await new Promise(resolve => setTimeout(resolve, 150))
  }
  if (!(await isPortOpen(apiPort))) {
    throw new Error(`eucli-rdd 未就绪：${lastError}${logPath ? `\n${tailFile(logPath, 40)}` : ''}`)
  }
  throw new Error(`eucli-rdd 的 /v1/ping 未通过：${lastError}${logPath ? `\n${tailFile(logPath, 40)}` : ''}`)
}

/** setup + serve + 等待就绪的完整启动。 */
export async function startServerStack({ cfd, serverData, apiPort, logsDir, repoRoot, logName }) {
  const profile = await setupServer({ cfd, serverData, apiPort, repoRoot })
  const { child, logPath } = serveServer({ cfd, serverData, logsDir, repoRoot, logName })
  let stopping = false
  child.once('exit', code => {
    if (!stopping) {
      process.stderr.write(`[rdd-stack] eucli-rdd 提前退出（退出码 ${code}）\n${tailFile(logPath, 40)}\n`)
      process.exit(1)
    }
  })
  const ping = await waitForServer({ apiPort, key: profile.key, logPath })
  return {
    child,
    logPath,
    profile,
    ping,
    base: `http://127.0.0.1:${apiPort}`,
    async stop() {
      stopping = true
      terminateProcessTree(child.pid)
    },
  }
}
