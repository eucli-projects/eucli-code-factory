// 真实隔离 eucli-cfd 的启动与收尾：只用自己的数据目录、端口与进程树。
// 端口一律由操作系统临时分配，绝不碰宿主机常驻服务（:9371）。
import fs from 'node:fs'
import net from 'node:net'
import path from 'node:path'

import {
  readServiceProfile,
  serveServer,
  setupServer,
  waitForServer,
} from '../../general-verification-tools/lib/cfd-stack.mjs'
import { createCfCli } from '../../general-verification-tools/lib/cf-client.mjs'
import { terminateProcessTree, waitForPortClosed } from '../../general-verification-tools/lib/process-probe.mjs'

/** 让操作系统分配一个当前空闲的回环端口。 */
export function findFreePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer()
    server.once('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address()
      server.close(error => (error ? reject(error) : resolve(port)))
    })
  })
}

/** 数据目录未初始化时执行一次真实 setup；已初始化时核对画像并复用。 */
export async function ensureServerData({ bins, repoRoot, serverData }) {
  if (fs.existsSync(path.join(serverData, 'server.toml'))) {
    return readServiceProfile(serverData).profile
  }
  const port = await findFreePort()
  const profile = await setupServer({
    cfd: bins.eucliCfd,
    serverData,
    apiPort: port,
    repoRoot,
  })
  return profile
}

/**
 * 在既有服务画像上常驻 serve，执行 action，结束后主动结束整棵进程树并等待端口关闭。
 * 服务画像的端口与 Key 是唯一权威，这里不改写它们。
 */
export async function withServer({ bins, repoRoot, serverData, logsDir, label, timeoutMs = 30_000 }, action) {
  const { profile } = readServiceProfile(serverData)
  fs.mkdirSync(logsDir, { recursive: true })
  const { child, logPath } = serveServer({
    cfd: bins.eucliCfd,
    serverData,
    logsDir,
    repoRoot,
    logName: `${label}.log`,
  })
  try {
    await waitForServer({ apiPort: profile.port, key: profile.key, logPath, timeoutMs })
    return await action({
      base: `http://127.0.0.1:${profile.port}`,
      profile,
      logPath,
      child,
    })
  } finally {
    terminateProcessTree(child.pid)
    await waitForPortClosed(profile.port, { timeoutMs: 15_000, label: `${label} API 端口` })
  }
}

/** 建立指向隔离服务器的客户端配置，返回真实 CLI 封装。 */
export async function connectCli({ bins, repoRoot, workDir, base, key }) {
  const configPath = path.join(workDir, 'client.toml')
  const cli = createCfCli({ cf: bins.eucliCf, configPath, cwd: repoRoot })
  await cli.configure(base, key)
  return { cli, configPath }
}

/** 读取一份画像的端口与 Key；Key 只在进程内使用，不写入摘要。 */
export function profileOf(serverData) {
  return readServiceProfile(serverData).profile
}
