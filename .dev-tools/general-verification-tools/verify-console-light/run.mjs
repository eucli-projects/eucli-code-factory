#!/usr/bin/env node
// verify-console-light 原子入口：按需构建真实产物，拉起隔离 eucli-rdd、
// 真实控制台后台与 Vite，再用无头浏览器经原生 CDP 验证界面（含真实鼠标拖拽排序）。
import { spawn } from 'node:child_process'
import fs from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { executeManagedAtom } from '../lib/atom.mjs'
import { binaryPaths, ensureBinaries } from '../lib/binaries.mjs'
import { sleep, terminateProcessTree, waitForPortClosed } from '../lib/process-probe.mjs'
import { assertRepoRoot, repoRootFrom, sanitizedEnv, tailFile } from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const manifest = path.join(repoRoot, 'launch', 'eucli-inst-console.toml')
const harness = path.join(repoRoot, '.dev-tools', 'general-verification-tools', 'verify-console-light', 'harness.mjs')
const viteEntry = path.join(repoRoot, 'eucli-repodesk-desktop', 'node_modules', 'vite', 'bin', 'vite.js')

const usage = `用法：node .dev-tools/general-verification-tools/verify-console-light/run.mjs [选项]

在隔离环境中启动 eucli-rdd、真实控制台后台与 Vite，用无头浏览器验证全部页面与鼠标拖拽排序。

选项：
  --skip-build   跳过按需构建，直接使用已有产物
  --standalone   不依赖外部 eucli-inst，自行分配临时端口与隔离目录运行（供本机与 CI 直跑）
  -h, --help     显示本帮助`

export function parseArgs(argv) {
  let skipBuild = false
  let standalone = false
  for (const arg of argv) {
    if (arg === '--skip-build') skipBuild = true
    else if (arg === '--standalone') standalone = true
    else if (arg === '-h' || arg === '--help') return { help: true, skipBuild, standalone }
    else throw new Error(`未知参数：${arg}`)
  }
  return { help: false, skipBuild, standalone }
}

function allocateFreePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer()
    server.unref()
    server.on('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const address = server.address()
      const port = typeof address === 'object' && address ? address.port : 0
      server.close(err => (err ? reject(err) : resolve(port)))
    })
  })
}

async function runStandalone({ skipBuild }) {
  process.stdout.write('[verify-console-light] 构建真实产物 ...\n')
  ensureBinaries(repoRoot, { skipBuild })
  const [apiPort, webPort] = await Promise.all([allocateFreePort(), allocateFreePort()])
  const leaseDir = fs.mkdtempSync(path.join(os.tmpdir(), 'eucli-rd-console-light-'))
  const dirs = {
    data: path.join(leaseDir, 'data'),
    temp: path.join(leaseDir, 'temp'),
    logs: path.join(leaseDir, 'logs'),
    userData: path.join(leaseDir, 'user-data'),
    evidence: path.join(leaseDir, 'evidence'),
  }
  for (const dir of Object.values(dirs)) fs.mkdirSync(dir, { recursive: true })

  const env = sanitizedEnv({
    EUCLI_VERIFY_BIN_DIR: binaryPaths(repoRoot).dir,
    EUCLI_INST_PORT_API: String(apiPort),
    EUCLI_INST_PORT_WEB: String(webPort),
    EUCLI_INST_DATA_DIR: dirs.data,
    EUCLI_INST_TEMP_DIR: dirs.temp,
    EUCLI_INST_LOGS_DIR: dirs.logs,
    EUCLI_INST_USER_DATA_DIR: dirs.userData,
    EUCLI_INST_EVIDENCE_DIR: dirs.evidence,
  })

  const supOutPath = path.join(dirs.logs, 'supervise.out.log')
  const supErrPath = path.join(dirs.logs, 'supervise.err.log')
  const supOutFd = fs.openSync(supOutPath, 'a')
  const supErrFd = fs.openSync(supErrPath, 'a')
  const sup = spawn(process.execPath, [harness, 'supervise'], {
    cwd: repoRoot,
    env,
    windowsHide: true,
    stdio: ['ignore', supOutFd, supErrFd],
  })
  fs.closeSync(supOutFd)
  fs.closeSync(supErrFd)

  try {
    const deadline = Date.now() + 180_000
    let ready = false
    while (Date.now() < deadline) {
      if (sup.exitCode !== null) {
        throw new Error(`supervise 提前退出（${sup.exitCode}）：\n${tailFile(supErrPath, 40)}`)
      }
      if (fs.readFileSync(supOutPath, 'utf8').includes('STACK_READY')) {
        ready = true
        break
      }
      await sleep(250)
    }
    if (!ready) {
      throw new Error(`等待 STACK_READY 超时：\n${tailFile(supErrPath, 40)}`)
    }

    const exitCode = await new Promise((resolve, reject) => {
      const child = spawn(process.execPath, [harness, 'verify'], {
        cwd: repoRoot,
        env,
        windowsHide: true,
        stdio: 'inherit',
      })
      child.on('error', reject)
      child.on('close', code => resolve(code ?? 1))
    })
    if (exitCode !== 0) {
      throw new Error(`verify-console-light 校验失败（退出码 ${exitCode}）\n${tailFile(supErrPath, 40)}`)
    }
  } finally {
    if (sup.pid) terminateProcessTree(sup.pid)
    await waitForPortClosed(apiPort, { timeoutMs: 15_000, label: `API 端口 ${apiPort}` }).catch(() => {})
    await waitForPortClosed(webPort, { timeoutMs: 15_000, label: `Web 端口 ${webPort}` }).catch(() => {})
    fs.rmSync(leaseDir, { recursive: true, force: true })
  }
}

async function main() {
  const options = parseArgs(process.argv.slice(2))
  if (options.help) {
    process.stdout.write(`${usage}\n`)
    return
  }
  if (!fs.existsSync(viteEntry)) {
    throw new Error(`缺少 ${viteEntry}；请先在 eucli-repodesk-desktop 执行 pnpm install`)
  }
  if (options.standalone) {
    await runStandalone(options)
    return
  }
  await executeManagedAtom({
    repoRoot,
    label: 'verify-console-light',
    manifest,
    vars: { binDir: binaryPaths(repoRoot).dir },
    command: [process.execPath, harness, 'verify'],
    build: () => {
      process.stdout.write('[verify-console-light] 构建真实产物 ...\n')
      ensureBinaries(repoRoot, { skipBuild: options.skipBuild })
    },
  })
}

const isDirectRun =
  process.argv[1] !== undefined &&
  pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url

if (isDirectRun) {
  main().catch(error => {
    process.stderr.write(`\nFAIL: ${error.stack || error.message}\n`)
    process.exitCode = 1
  })
}
