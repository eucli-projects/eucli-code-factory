// 控制台轻量直连栈的共用启动逻辑：连接配置、真实 Go 侧车、Vite 浏览器直连适配层。
// verify-console-light 与 verify-testdata 共用同一份实现，避免两套启动口径漂移。
import assert from 'node:assert/strict'
import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { sanitizedEnv, spawnLogged, tailFile, writeJsonEvidence } from './runtime.mjs'
import { terminateProcessTree, waitForPortClosed } from './process-probe.mjs'

const DEV_ENDPOINT = 'dev-endpoint.json'

/** 写入控制台侧车使用的外部连接配置。 */
export function writeConnectionToml(file, server, key) {
  fs.mkdirSync(path.dirname(file), { recursive: true })
  fs.writeFileSync(file, `mode = "external"\nserver = ${JSON.stringify(server)}\nkey = ${JSON.stringify(key)}\n`, 'utf8')
}

/** 等待侧车在日志里写出 ready 帧，返回 ipc 信息。 */
export async function waitForConsoleReady(logPath, { timeoutMs = 20_000 } = {}) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      for (const line of fs.readFileSync(logPath, 'utf8').split(/\r?\n/)) {
        const text = line.trim()
        if (!text.startsWith('{')) continue
        let frame
        try {
          frame = JSON.parse(text)
        } catch {
          continue
        }
        if (frame.type === 'ready' && String(frame.ipc?.url || '').startsWith('ws://127.0.0.1:')) {
          return frame.ipc
        }
      }
    } catch {
      /* 日志还没写出来 */
    }
    await new Promise(resolve => setTimeout(resolve, 100))
  }
  throw new Error(`控制台后台在 ${timeoutMs}ms 内没有写出就绪信息\n${tailFile(logPath, 40)}`)
}

const HTTP_PROBE_TIMEOUT_MS = 3000

/** 轮询一个返回 2xx 的地址。 */
export async function waitForHttp(
  url,
  { timeoutMs = 60_000, probeTimeoutMs = HTTP_PROBE_TIMEOUT_MS } = {},
) {
  const deadline = Date.now() + timeoutMs
  let lastError = ''
  while (Date.now() < deadline) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(probeTimeoutMs) })
      if (response.ok) return response
      lastError = `HTTP ${response.status}`
    } catch (error) {
      lastError = error.message
    }
    await new Promise(resolve => setTimeout(resolve, 200))
  }
  throw new Error(`等待 ${url} 超时：${lastError}`)
}

/**
 * 启动真实控制台 Go 侧车与 Vite，并核验开发端点与侧车就绪信息一致。
 * 调用方负责在租约结束时结束返回的进程；stop() 会主动结束两棵进程树。
 */
export async function startConsoleStack({
  bins,
  consoleDir,
  serverBase,
  key,
  consoleData,
  tempDir,
  webPort,
  logsDir,
  viteEntry,
}) {
  writeConnectionToml(path.join(consoleData, 'connection.toml'), serverBase, key)
  const token = crypto.randomBytes(24).toString('hex')
  const consoleLog = path.join(logsDir, 'console.log')
  const openFolderRecord = path.join(tempDir, 'opened-folders.log')
  const backend = spawnLogged(bins.consoleBackend, [], {
    cwd: tempDir,
    env: sanitizedEnv({
      FW_APP_SESSION_TOKEN: token,
      FW_APP_DATA_DIR: consoleData,
      EUCLI_REPODESK_OPEN_FOLDER_RECORD: openFolderRecord,
    }),
    logPath: consoleLog,
    label: 'eucli-repodesk-backend',
  })
  const ready = await waitForConsoleReady(consoleLog)
  const devEndpointFile = path.join(tempDir, DEV_ENDPOINT)
  writeJsonEvidence(tempDir, DEV_ENDPOINT, {
    url: ready.url,
    token,
    dataDir: consoleData,
  })

  if (!fs.existsSync(viteEntry)) {
    throw new Error(`找不到 Vite：${viteEntry}；请先在 eucli-repodesk-desktop 执行 pnpm install`)
  }
  const viteLog = path.join(logsDir, 'vite.log')
  const vite = spawnLogged(
    process.execPath,
    [viteEntry, '--host', '127.0.0.1', '--port', String(webPort), '--strictPort'],
    {
      cwd: consoleDir,
      env: sanitizedEnv({
        EUCLI_REPODESK_BROWSER_DIRECT: '1',
        EUCLI_REPODESK_VITE_CACHE_DIR: path.join(tempDir, 'vite-cache'),
        EUCLI_REPODESK_DEV_ENDPOINT_FILE: devEndpointFile,
      }),
      logPath: viteLog,
      label: 'vite',
    },
  )
  await waitForHttp(`http://127.0.0.1:${webPort}/`)
  const endpointResponse = await fetch(`http://127.0.0.1:${webPort}/__eucli_repodesk_dev_endpoint`)
  if (!endpointResponse.ok) {
    throw new Error(`开发端点返回 HTTP ${endpointResponse.status}：${await endpointResponse.text()}`)
  }
  const endpoint = await endpointResponse.json()
  assert.equal(endpoint.url, ready.url)
  assert.equal(endpoint.token, token)

  let stopped = false
  return {
    backend,
    vite,
    token,
    ready,
    devEndpointFile,
    openFolderRecord,
    consoleLog,
    viteLog,
    async stop() {
      if (stopped) return
      stopped = true
      terminateProcessTree(vite.pid)
      terminateProcessTree(backend.pid)
      await waitForPortClosed(webPort, { timeoutMs: 15_000, label: 'Vite 端口' })
    },
  }
}
