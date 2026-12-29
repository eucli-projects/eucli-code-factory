#!/usr/bin/env node
// verify-console-desktop-silent 的托管脚本，两种模式：
//   supervise  把已装配的桌面包（含随包内置 eucli-rdd 与 eucli-rdd-gitview）复制进租约，
//              注入隔离 APPDATA / LOCALAPPDATA / WebView2 目录与 CDP 端口，以无可见窗口姿态启动；
//   verify     附着 WebView2 CDP，核验开箱即用内置服务器直连、零可见窗口、数据落点与整树优雅退出。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { attachPageTarget, waitForJson } from '../lib/cdp.mjs'
import { readServiceProfile } from '../lib/rdd-stack.mjs'
import {
  assertRepoRoot,
  readJsonIfExists,
  Reporter,
  repoRootFrom,
  sanitizedEnv,
  setExitCodeFrom,
  spawnLogged,
  tailFile,
  writeJsonEvidence,
} from '../lib/runtime.mjs'
import {
  isProcessAlive,
  isUserFacingWindow,
  processTree,
  terminateProcessTree,
  visibleWindowsForPids,
  waitForPidsGone,
  waitForPortClosed,
} from '../lib/process-probe.mjs'

assertRepoRoot(repoRootFrom(import.meta.url))
const STACK_STATE = 'stack-state.json'
const DESKTOP_IDENTIFIER_BASE = 'com.fastwindow.euclicodefactoryconsole.dev'

const requiredEnv = name => {
  const value = String(process.env[name] || '').trim()
  if (!value) throw new Error(`缺少环境变量 ${name}：必须由 eucli-inst 租约注入`)
  return value
}

function leaseContext() {
  const tempDir = requiredEnv('EUCLI_INST_TEMP_DIR')
  return {
    cdpPort: Number(requiredEnv('EUCLI_INST_PORT_CDP')),
    apiPort: Number(requiredEnv('EUCLI_INST_PORT_API')),
    dataDir: requiredEnv('EUCLI_INST_DATA_DIR'),
    tempDir,
    logsDir: requiredEnv('EUCLI_INST_LOGS_DIR'),
    userDataDir: requiredEnv('EUCLI_INST_USER_DATA_DIR'),
    evidenceDir: process.env.EUCLI_INST_EVIDENCE_DIR || '',
    stateFile: path.join(tempDir, STACK_STATE),
  }
}

function ensureInside(parent, child, label) {
  const parentPath = path.resolve(parent).toLowerCase()
  const childPath = path.resolve(child).toLowerCase()
  if (!childPath.startsWith(parentPath + path.sep)) {
    throw new Error(`${label} 必须落在租约目录内：${child} 不在 ${parent} 下`)
  }
}

async function waitForControlReady(logPath, { timeoutMs = 30_000 } = {}) {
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
        if (frame.type === 'fw-app-control-ready' && String(frame.control?.url || '').startsWith('http://127.0.0.1:')) {
          return frame.control
        }
      }
    } catch {
      /* 日志还没写出来 */
    }
    await new Promise(resolve => setTimeout(resolve, 100))
  }
  throw new Error(`桌面应用在 ${timeoutMs}ms 内没有写出控制端点\n${tailFile(logPath, 60)}`)
}

// ---------------------------------------------------------------------------
// supervise
// ---------------------------------------------------------------------------

async function supervise() {
  const ctx = leaseContext()
  const appSource = requiredEnv('EUCLI_VERIFY_APP_DIR')
  const appDir = path.join(ctx.tempDir, 'desktop-app')
  ensureInside(ctx.tempDir, appDir, '桌面装配副本')
  fs.rmSync(appDir, { recursive: true, force: true })
  fs.cpSync(appSource, appDir, { recursive: true })

  const manifest = readJsonIfExists(path.join(appDir, 'fw-app.json'))
  if (!manifest) throw new Error(`装配包缺少 fw-app.json：${appDir}`)
  const exeName = String(manifest.package?.windowsExecutable || 'eucli-repodesk.exe')
  const appExe = path.join(appDir, exeName)
  assert.equal(fs.existsSync(appExe), true, `装配包缺少可执行文件：${appExe}`)

  const instance = `verify-${requiredEnv('EUCLI_INST_LEASE_ID')}`
  fs.writeFileSync(
    path.join(appDir, 'launch.local.json'),
    `${JSON.stringify({ instance, dataDir: ctx.dataDir, builtinServerPort: ctx.apiPort }, null, 2)}\n`,
    'utf8',
  )
  fs.mkdirSync(path.join(ctx.dataDir, 'webview2'), { recursive: true })
  const appData = path.join(ctx.userDataDir, 'AppData', 'Roaming')
  const localAppData = path.join(ctx.userDataDir, 'AppData', 'Local')
  fs.mkdirSync(appData, { recursive: true })
  fs.mkdirSync(localAppData, { recursive: true })

  const logPath = path.join(ctx.logsDir, 'desktop-app.log')
  const child = spawnLogged(appExe, ['--fw-action', 'hide'], {
    cwd: appDir,
    env: sanitizedEnv({
      APPDATA: appData,
      LOCALAPPDATA: localAppData,
      FW_APP_DATA_DIR: ctx.dataDir,
      WEBVIEW2_USER_DATA_FOLDER: path.join(ctx.dataDir, 'webview2'),
      WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS: `--remote-debugging-port=${ctx.cdpPort}`,
    }),
    logPath,
    label: 'desktop app',
  })
  child.once('exit', code => {
    process.stderr.write(`[verify-console-desktop-silent] 桌面应用提前退出（退出码 ${code}）\n${tailFile(logPath, 60)}\n`)
    process.exit(1)
  })

  const control = await waitForControlReady(logPath)
  await waitForJson(`http://127.0.0.1:${ctx.cdpPort}/json/list`, { timeoutMs: 60_000 })

  writeJsonEvidence(ctx.tempDir, STACK_STATE, {
    appPid: child.pid,
    appDir,
    appExe,
    exeName,
    dataDir: ctx.dataDir,
    userDataDir: ctx.userDataDir,
    cdpPort: ctx.cdpPort,
    apiPort: ctx.apiPort,
    instance,
    identifier: `${DESKTOP_IDENTIFIER_BASE}.${instance}`,
    control,
  })

  const shutdown = () => {
    terminateProcessTree(child.pid)
    process.exit(0)
  }
  process.on('SIGTERM', shutdown)
  process.on('SIGINT', shutdown)

  process.stdout.write(`STACK_READY cdp=${ctx.cdpPort}\n`)
  setInterval(() => {}, 1 << 30)
}

// ---------------------------------------------------------------------------
// verify
// ---------------------------------------------------------------------------

const CONTROL_REQUEST_TIMEOUT_MS = 10_000

async function postControl(control, action, { timeoutMs = CONTROL_REQUEST_TIMEOUT_MS } = {}) {
  const body = JSON.stringify({ action })
  const response = await fetch(`${control.url}/control`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-FW-Control-Token': control.token,
      'Content-Length': String(Buffer.byteLength(body)),
    },
    body,
    signal: AbortSignal.timeout(timeoutMs),
  })
  const text = await response.text()
  let json
  try {
    json = JSON.parse(text)
  } catch {
    json = undefined
  }
  return { status: response.status, text, json }
}

function singleInstanceStatePath(userDataDir, identifier) {
  return path.join(
    userDataDir,
    'AppData',
    'Local',
    'FastWindow',
    'RegisteredApps',
    identifier.replace(/[^a-zA-Z0-9._-]/g, '_'),
    'single-instance.json',
  )
}

async function verify() {
  const ctx = leaseContext()
  const state = readJsonIfExists(ctx.stateFile)
  if (!state) throw new Error(`缺少托管状态文件：${ctx.stateFile}`)
  const reporter = new Reporter('verify-console-desktop-silent', { evidenceDir: ctx.evidenceDir })
  let page
  let finished = false

  try {
    await reporter.step('1/4 WebView2 CDP、内置服务器开箱直连与隐藏窗口', async () => {
      page = await attachPageTarget({
        port: ctx.cdpPort,
        predicate: target => target.type === 'page' && !String(target.url || '').startsWith('devtools://'),
        timeoutMs: 60_000,
      })
      await page.waitForFunction('Boolean(document.querySelector(".cc-shell"))', {
        timeoutMs: 60_000,
        label: '控制台外壳挂载（Go 侧车与内置 eucli-rdd 自动启动就绪）',
      })
      // 无 connection.toml 时自动启动随包内置 eucli-rdd，直接进入总览页，无需手工配置。
      await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent === "仓库与开发空间"', {
        timeoutMs: 30_000,
        label: '开箱即用直接进入总览页',
      })

      await page.clickByText('.cc-sidebar__item', '连接设置')
      await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent === "连接设置"', {
        timeoutMs: 30_000,
        label: '连接设置页',
      })
      await page.waitForFunction('document.body?.innerText?.includes("内置服务器")', {
        timeoutMs: 30_000,
        label: '连接模式显示内置服务器',
      })
      await page.waitForFunction(
        `document.body?.innerText?.includes(${JSON.stringify(state.dataDir)})`,
        { timeoutMs: 30_000, label: '租约数据目录文本' },
      )

      const builtinServerData = path.join(state.dataDir, 'server')
      const { profile } = readServiceProfile(builtinServerData)
      const maskedKey = `${profile.key.slice(0, 4)}${'*'.repeat(8)}`
      const body = await page.bodyText()
      assert.equal(body.includes(profile.key), false, '界面不得泄露内置服务器明文 Key')
      assert.ok(body.includes(maskedKey), '界面应展示内置服务器打码 Key')
      assert.ok(body.includes(`http://127.0.0.1:${state.apiPort}`), '界面应展示租约覆写的内置服务器监听地址')
      assert.ok(body.includes(state.dataDir), '本机后台应展示租约数据目录')

      const appTree = processTree(state.appPid)
      const appPids = appTree.map(entry => entry.pid)
      assert.ok(appPids.length >= 3, '桌面应用应包含 WebView2、Go 侧车与内置 eucli-rdd 子进程')

      const visible = []
      const excluded = []
      for (let sample = 0; sample < 3; sample += 1) {
        const windows = visibleWindowsForPids(appPids)
        visible.push(...windows.filter(isUserFacingWindow))
        excluded.push(...windows.filter(window => !isUserFacingWindow(window)))
        if (visible.length > 0) break
        await new Promise(resolve => setTimeout(resolve, 400))
      }
      assert.deepEqual(
        visible.map(window => `${window.pid}:${window.title}`),
        [],
        'Win32 顶层可见窗口数必须为 0',
      )

      const suffix = process.platform === 'win32' ? '.exe' : ''
      const appProcess = appTree.find(entry => entry.pid === state.appPid)
      assert.equal(appProcess?.path.toLowerCase(), state.appExe.toLowerCase(), '桌面主程序必须来自租约副本')
      const backend = appTree.find(entry => /eucli-repodesk-backend/.test(entry.name || entry.path || ''))
      assert.ok(backend, '必须存在真实 Go 后台侧车进程')
      const expectedBackend = path.join(state.appDir, `eucli-repodesk-backend${suffix}`)
      assert.equal(backend.path.toLowerCase(), expectedBackend.toLowerCase(), 'Go 侧车必须来自租约内装配副本')
      const builtinServer = appTree.find(entry => /eucli-rdd(\.exe)?$/i.test(entry.path || entry.name || ''))
      assert.ok(builtinServer, '必须存在自动拉起的内置 eucli-rdd 进程')
      const expectedBuiltin = path.join(state.appDir, `eucli-rdd${suffix}`)
      assert.equal(builtinServer.path.toLowerCase(), expectedBuiltin.toLowerCase(), '内置服务器必须来自租约内装配副本')

      const webview = appTree.filter(entry => /msedgewebview2/i.test(entry.name || entry.path || ''))
      assert.ok(webview.length >= 1, 'WebView2 内核进程应存在')

      reporter.fact('webview', {
        appPid: state.appPid,
        appPath: appProcess.path,
        backendPath: backend.path,
        builtinServerPath: builtinServer.path,
        webviewPids: webview.map(entry => entry.pid),
        visibleWindows: 0,
        excludedHelperWindows: excluded.map(window => ({
          pid: window.pid,
          className: window.className,
          exStyle: window.exStyle,
        })),
      })
    })

    await reporter.step('2/4 数据与单实例状态落在租约目录', async () => {
      const singleInstance = singleInstanceStatePath(state.userDataDir, state.identifier)
      assert.equal(fs.existsSync(singleInstance), true, `单实例状态不在租约目录：${singleInstance}`)
      const instanceState = readJsonIfExists(singleInstance)
      assert.equal(instanceState.pid, state.appPid)
      assert.equal(instanceState.desktopIdentifier, state.identifier)
      assert.match(String(instanceState.addr || ''), /^127\.0\.0\.1:\d+$/)
      const webviewDir = path.join(state.dataDir, 'webview2')
      assert.equal(fs.existsSync(webviewDir), true)
      assert.ok(fs.readdirSync(webviewDir).length > 0, 'WebView2 数据目录应有实际内容')
      ensureInside(ctx.dataDir, webviewDir, 'WebView2 数据目录')
      ensureInside(ctx.userDataDir, singleInstance, '单实例状态文件')
      reporter.fact('isolation', { singleInstance, webviewDir, identifier: state.identifier })
    })

    await reporter.step('3/4 零 console error / 零 pageerror', async () => {
      assert.equal(page.diagnostics.consoleErrors.length, 0, `控制台错误：${JSON.stringify(page.diagnostics.consoleErrors)}`)
      assert.equal(page.diagnostics.pageErrors.length, 0, `未捕获异常：${JSON.stringify(page.diagnostics.pageErrors)}`)
      assert.equal(page.diagnostics.logErrors.length, 0, `error 级日志：${JSON.stringify(page.diagnostics.logErrors)}`)
      reporter.fact('diagnostics', page.diagnostics.summary())
    })

    await reporter.step('4/4 统一关停并核验整树（含内置服务器）与端口', async () => {
      const pids = processTree(state.appPid).map(entry => entry.pid)
      const response = await postControl(state.control, 'close')
      assert.equal(response.status, 200, `控制端点应接受 close：${response.text}`)
      assert.equal(response.json?.ok, true)
      await waitForPidsGone(pids, { timeoutMs: 20_000, label: '桌面应用与内置服务器进程树' })
      await waitForPortClosed(ctx.cdpPort, { timeoutMs: 15_000, label: 'WebView2 CDP 端口' })
      const singleInstance = singleInstanceStatePath(state.userDataDir, state.identifier)
      assert.equal(fs.existsSync(singleInstance), false, '统一关停后单实例状态应被清理')
      assert.equal(isProcessAlive(state.appPid), false)
      reporter.fact('shutdown', { closedPids: pids, cdpPort: ctx.cdpPort })
    })

    finished = true
    const report = reporter.finish({ ok: true })
    assert.equal(report.ok, true)
    process.stdout.write(`\n[verify-console-desktop-silent] ALL PASS（${reporter.steps.filter(step => step.ok === true).length} 项）\n`)
  } finally {
    if (page) page.close()
    if (!finished) {
      try {
        terminateProcessTree(state.appPid)
      } catch {
        /* 已经退出 */
      }
      reporter.fail(new Error('验证未完成'))
    }
  }
}

const mode = process.argv[2]
if (mode === 'supervise') {
  supervise().catch(error => {
    process.stderr.write(`[verify-console-desktop-silent] supervise 失败：${error.stack || error.message}\n`)
    process.exit(1)
  })
} else if (mode === 'verify') {
  verify().catch(error => {
    setExitCodeFrom(error)
  })
} else {
  process.stderr.write('用法：harness.mjs <supervise|verify>\n')
  process.exit(2)
}
