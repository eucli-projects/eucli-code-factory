#!/usr/bin/env node
// verify-console-light 的托管脚本，两种模式：
//   supervise  在租约内起隔离 eucli-cfd、铺演示数据、拉起真实控制台后台与 Vite，就绪后打印 STACK_READY；
//   verify     用无头 Chromium/Edge 经原生 CDP 走完总览、空间四标签、反馈、指南与连接设置。
//
// 全部子进程都在 eucli-inst 的 Job Object 内，租约结束时整棵树由内核终止。
import assert from 'node:assert/strict'
import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { launchHeadlessBrowser, attachPageTarget } from '../lib/cdp.mjs'
import {
  prepareIsolatedBinaries,
  readServiceProfile,
  startServerStack,
} from '../lib/cfd-stack.mjs'
import { createCfCli, gitOutput } from '../lib/cf-client.mjs'
import {
  assertRepoRoot,
  readJsonIfExists,
  Reporter,
  repoRootFrom,
  runProcess,
  sanitizedEnv,
  setExitCodeFrom,
  spawnLogged,
  tailFile,
  writeJsonEvidence,
} from '../lib/runtime.mjs'
import { isProcessAlive, listProcesses, processTree, waitForPortClosed } from '../lib/process-probe.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const consoleDir = path.join(repoRoot, 'eucli-cf-console')
const STACK_STATE = 'stack-state.json'
const DEV_ENDPOINT = 'dev-endpoint.json'

const requiredEnv = name => {
  const value = String(process.env[name] || '').trim()
  if (!value) throw new Error(`缺少环境变量 ${name}：必须由 eucli-inst 租约注入`)
  return value
}

function leaseContext() {
  const tempDir = requiredEnv('EUCLI_INST_TEMP_DIR')
  return {
    apiPort: Number(requiredEnv('EUCLI_INST_PORT_API')),
    webPort: Number(requiredEnv('EUCLI_INST_PORT_WEB')),
    dataDir: requiredEnv('EUCLI_INST_DATA_DIR'),
    tempDir,
    logsDir: requiredEnv('EUCLI_INST_LOGS_DIR'),
    userDataDir: requiredEnv('EUCLI_INST_USER_DATA_DIR'),
    evidenceDir: process.env.EUCLI_INST_EVIDENCE_DIR || '',
    stateFile: path.join(tempDir, STACK_STATE),
    devEndpointFile: path.join(tempDir, DEV_ENDPOINT),
  }
}

async function waitForConsoleReady(logPath, { timeoutMs = 20_000 } = {}) {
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

async function waitForHttp(url, { timeoutMs = 60_000 } = {}) {
  const deadline = Date.now() + timeoutMs
  let lastError = ''
  while (Date.now() < deadline) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(3000) })
      if (response.ok) return response
      lastError = `HTTP ${response.status}`
    } catch (error) {
      lastError = error.message
    }
    await new Promise(resolve => setTimeout(resolve, 200))
  }
  throw new Error(`等待 ${url} 超时：${lastError}`)
}

function writeConnectionToml(file, server, key) {
  fs.mkdirSync(path.dirname(file), { recursive: true })
  fs.writeFileSync(file, `server = ${JSON.stringify(server)}\nkey = ${JSON.stringify(key)}\n`, 'utf8')
}

// ---------------------------------------------------------------------------
// supervise
// ---------------------------------------------------------------------------

async function supervise() {
  const ctx = leaseContext()
  const bins = prepareIsolatedBinaries({
    tempDir: ctx.tempDir,
    sourceDir: process.env.EUCLI_VERIFY_BIN_DIR,
  })
  const serverData = path.join(ctx.dataDir, 'server')
  const stack = await startServerStack({
    cfd: bins.eucliCfd,
    serverData,
    apiPort: ctx.apiPort,
    logsDir: ctx.logsDir,
    repoRoot,
  })

  // 演示空间与源仓库全部落在租约数据目录。
  const spacesParent = path.join(ctx.dataDir, 'spaces')
  fs.mkdirSync(spacesParent, { recursive: true })
  const clientConfig = path.join(ctx.tempDir, 'client.toml')
  const cli = createCfCli({ cf: bins.eucliCf, configPath: clientConfig, cwd: repoRoot })
  await cli.configure(stack.base, stack.profile.key)

  const fixture = await runProcess(
    bins.testdata,
    ['build', '-out', path.join(ctx.tempDir, 'fixture'), '-scenario', 'gitview', '-branches', '1'],
    { cwd: repoRoot, env: sanitizedEnv(), label: 'eucli-cf-testdata build', timeoutMs: 120_000 },
  )
  const fixtureInfo = JSON.parse(fixture.stdout)
  const registration = await cli.json(['init', fixtureInfo.repo], { cwd: spacesParent })
  // 本机全局 core.autocrlf=true 会把索引里的 LF 检出成 CRLF，而 testdata 的
  // dirty/verify 以 autocrlf=false 比对，会误判整棵树都被修改。开发空间自己的
  // 仓库配置关掉转换，后续开出的分支工作树就与索引保持同一套 LF。
  await gitOutput(
    ['-C', path.join(registration.root, path.basename(fixtureInfo.repo)), 'config', 'core.autocrlf', 'false'],
    { cwd: repoRoot },
  )
  const task = await cli.json(['task', 'new', 'hello', '--space', registration.id])
  const branch = '001-hello/feature'
  const opened = await cli.json(['branch', 'new', branch, '--space', registration.id])
  const worktree = opened.worktree

  // 一次真实提交 + 一组已暂存/未暂存改动，让 Git 视图同时有历史与工作区内容。
  fs.mkdirSync(path.join(worktree, 'notes'), { recursive: true })
  fs.writeFileSync(path.join(worktree, 'notes', 'feature.md'), '# 演示分支\n\n用于控制台验证的提交。\n', 'utf8')
  await gitOutput(['-C', worktree, 'add', '--', 'notes/feature.md'], { cwd: repoRoot })
  await gitOutput(
    ['-C', worktree, '-c', 'user.name=验证', '-c', 'user.email=verify@example.com', 'commit', '-q', '-m', '演示：新增说明文件'],
    { cwd: repoRoot },
  )
  await runProcess(bins.testdata, ['dirty', '-worktree', worktree], {
    cwd: repoRoot,
    env: sanitizedEnv(),
    label: 'eucli-cf-testdata dirty',
    timeoutMs: 120_000,
  })

  const prTitle = '演示 PR'
  const pr = await cli.json([
    'pr', 'create',
    '--title', prTitle,
    '--desc', '## 演示\n\n这是隔离验证用的 PR。',
    branch,
    '--space', registration.id,
  ])
  const feedbackTitle = '演示反馈'
  const feedback = await cli.json([
    'feedback', 'add',
    '--kind', 'pain',
    '--title', feedbackTitle,
    '--detail', '控制台验证用的反馈内容。',
    '--space', registration.id,
    '--branch', branch,
  ])

  // 真实控制台后台：连接配置指向隔离 eucli-cfd。
  const consoleData = path.join(ctx.dataDir, 'console')
  writeConnectionToml(path.join(consoleData, 'connection.toml'), stack.base, stack.profile.key)
  const consoleToken = crypto.randomBytes(24).toString('hex')
  const consoleLog = path.join(ctx.logsDir, 'console.log')
  const consoleBackend = spawnLogged(bins.consoleBackend, [], {
    cwd: ctx.tempDir,
    env: sanitizedEnv({ FW_APP_SESSION_TOKEN: consoleToken, FW_APP_DATA_DIR: consoleData }),
    logPath: consoleLog,
    label: 'eucli-cf-console backend',
  })
  const ready = await waitForConsoleReady(consoleLog)
  writeJsonEvidence(ctx.tempDir, DEV_ENDPOINT, {
    url: ready.url,
    token: consoleToken,
    dataDir: consoleData,
  })

  // Vite：仅 serve 模式启用浏览器直连适配层，缓存改道租约临时目录。
  const viteEntry = path.join(consoleDir, 'node_modules', 'vite', 'bin', 'vite.js')
  if (!fs.existsSync(viteEntry)) {
    throw new Error(`找不到 Vite：${viteEntry}；请先在 eucli-cf-console 执行 pnpm install`)
  }
  const viteLog = path.join(ctx.logsDir, 'vite.log')
  const vite = spawnLogged(
    process.execPath,
    [viteEntry, '--host', '127.0.0.1', '--port', String(ctx.webPort), '--strictPort'],
    {
      cwd: consoleDir,
      env: sanitizedEnv({
        EUCLI_CF_CONSOLE_BROWSER_DIRECT: '1',
        EUCLI_CF_CONSOLE_VITE_CACHE_DIR: path.join(ctx.tempDir, 'vite-cache'),
        EUCLI_CF_CONSOLE_DEV_ENDPOINT_FILE: ctx.devEndpointFile,
      }),
      logPath: viteLog,
      label: 'vite',
    },
  )
  await waitForHttp(`http://127.0.0.1:${ctx.webPort}/`)
  const endpointResponse = await fetch(`http://127.0.0.1:${ctx.webPort}/__eucli_cf_console_dev_endpoint`)
  if (!endpointResponse.ok) {
    throw new Error(`开发端点返回 HTTP ${endpointResponse.status}：${await endpointResponse.text()}`)
  }
  const endpoint = await endpointResponse.json()
  assert.equal(endpoint.url, ready.url)
  assert.equal(endpoint.token, consoleToken)

  for (const [label, child, log] of [
    ['控制台后台', consoleBackend, consoleLog],
    ['Vite', vite, viteLog],
  ]) {
    child.once('exit', code => {
      process.stderr.write(`[verify-console-light] ${label} 提前退出（退出码 ${code}）\n${tailFile(log, 40)}\n`)
      process.exit(1)
    })
  }

  writeJsonEvidence(ctx.tempDir, STACK_STATE, {
    serverPid: stack.child.pid,
    consolePid: consoleBackend.pid,
    vitePid: vite.pid,
    apiPort: ctx.apiPort,
    webPort: ctx.webPort,
    spaceId: registration.id,
    spaceRoot: registration.root,
    spaceName: path.basename(registration.root),
    branch,
    worktree,
    taskName: task.name,
    prId: pr.id,
    prTitle,
    feedbackId: feedback.id,
    feedbackTitle,
    consoleData,
    consoleReadyUrl: ready.url,
  })

  const shutdown = () => {
    for (const child of [vite, consoleBackend, stack.child]) {
      try {
        if (child.pid) process.kill(child.pid, 'SIGTERM')
      } catch {
        /* 已经退出 */
      }
    }
    process.exit(0)
  }
  process.on('SIGTERM', shutdown)
  process.on('SIGINT', shutdown)

  process.stdout.write(`STACK_READY api=${ctx.apiPort} web=${ctx.webPort}\n`)
  setInterval(() => {}, 1 << 30)
}

// ---------------------------------------------------------------------------
// verify
// ---------------------------------------------------------------------------

async function verify() {
  const ctx = leaseContext()
  const state = readJsonIfExists(ctx.stateFile)
  if (!state) throw new Error(`缺少托管状态文件：${ctx.stateFile}`)
  const reporter = new Reporter('verify-console-light', { evidenceDir: ctx.evidenceDir })
  const { profile } = readServiceProfile(path.join(ctx.dataDir, 'server'))
  const maskedKey = `${profile.key.slice(0, 4)}${'*'.repeat(8)}`
  const baseUrl = `http://127.0.0.1:${ctx.webPort}`
  let browser
  let page
  let finished = false

  try {
    await reporter.step('1/6 无头浏览器与总览页', async () => {
      browser = await launchHeadlessBrowser({
        userDataDir: path.join(ctx.tempDir, 'browser-profile'),
        logPath: path.join(ctx.logsDir, 'browser.log'),
      })
      page = await attachPageTarget({ port: browser.port })
      await page.navigate(`${baseUrl}/`, { timeoutMs: 45_000 })
      await page.waitForFunction('Boolean(document.querySelector(".cc-shell"))', {
        timeoutMs: 45_000,
        label: '控制台外壳挂载（后台连接成功）',
      })
      await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent?.includes("开发空间")', {
        timeoutMs: 30_000,
        label: '总览页标题',
      })
      await page.waitForFunction(
        `document.querySelector('.cc-card__name')?.textContent === ${JSON.stringify(state.spaceName)}`,
        { timeoutMs: 30_000, label: `总览页出现开发空间 ${state.spaceName}` },
      )
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-card__footer")].some(node => node.textContent.includes("主分支"))',
        { timeoutMs: 30_000, label: '开发空间卡片状态就绪' },
      )
      const overview = await page.textContent('.cc-content')
      assert.match(overview, /活跃分支/)
      assert.match(overview, /待处理 PR/)
      reporter.fact('overview', { space: state.spaceName, url: baseUrl })
    })

    await reporter.step('2/6 开发空间分支与 PR 标签页', async () => {
      await page.clickSelector('.cc-card__body')
      await page.waitForFunction(
        'document.querySelector(".cc-tabs")?.textContent?.includes("分支（1）") && document.querySelector(".cc-tabs")?.textContent?.includes("PR（1）")',
        { timeoutMs: 30_000, label: '空间状态与 PR 数量加载完成' },
      )
      const tabs = await page.textContent('.cc-tabs')
      assert.match(tabs, /分支（1）/)
      assert.match(tabs, /PR（1）/)
      assert.match(tabs, /Git/)
      assert.match(tabs, /任务/)

      await page.waitForFunction(
        `document.querySelector('.cc-table tbody tr')?.textContent?.includes(${JSON.stringify(state.branch)})`,
        { timeoutMs: 30_000, label: '分支表格出现演示分支' },
      )
      const branches = await page.textContent('.cc-table')
      assert.match(branches, /001-feature/)
      assert.match(branches, /pr-001/)

      await page.clickByText('.cc-tabs__tab', 'PR（')
      await page.waitForFunction('Boolean(document.querySelector(".cc-pr-card"))', { timeoutMs: 30_000, label: 'PR 卡片' })
      const prList = await page.textContent('.cc-pr-list')
      assert.match(prList, /pr-001/)
      assert.match(prList, new RegExp(state.prTitle))
      const markdown = await page.textContent('.cc-pr-list .cc-markdown')
      assert.match(markdown, /这是隔离验证用的 PR/)
      reporter.fact('branchesPr', { branch: state.branch, pr: state.prId })
    })

    await reporter.step('3/6 Git 标签页的改动与提交历史', async () => {
      await page.clickByText('.cc-tabs__tab', 'Git')
      await page.waitForFunction('Boolean(document.querySelector(".cc-git-tab"))', { timeoutMs: 30_000, label: 'Git 标签页' })
      await page.setSelectValue('.cc-git__picker select', state.branch)
      await page.waitForFunction(
        'document.querySelector(".cc-git-changes__title")?.textContent?.includes("已暂存")',
        { timeoutMs: 30_000, label: '工作区已暂存分组' },
      )
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-git-history__file")].some(node => node.textContent.includes("dirty/modify-unstaged.txt"))',
        { timeoutMs: 30_000, label: '未暂存文件行' },
      )
      await page.clickByText('.cc-git-history__file', 'dirty/modify-unstaged.txt')
      await page.waitForFunction(
        'Boolean(document.querySelector(".cc-git__main .cc-git-codeview, .cc-git__main .cc-git-diff"))',
        { timeoutMs: 30_000, label: '选中文档的 diff 渲染' },
      )

      await page.clickByText('.cc-segmented__item', '提交历史')
      await page.waitForFunction('Boolean(document.querySelector(".cc-git-history__list li"))', {
        timeoutMs: 30_000,
        label: '提交历史列表',
      })
      const history = await page.textContent('.cc-git-history__list')
      assert.match(history, /准备未提交改动用的基线文件/)
      await page.clickSelector('.cc-git-history__item')
      await page.waitForFunction('Boolean(document.querySelector(".cc-git-history__files"))', {
        timeoutMs: 30_000,
        label: '提交的文件清单',
      })
      await page.clickSelector('.cc-git-history__files .cc-git-history__file')
      await page.waitForFunction('Boolean(document.querySelector(".cc-git-commit-detail"))', {
        timeoutMs: 30_000,
        label: '提交详情',
      })
      reporter.fact('git', { branch: state.branch, historySummary: '准备未提交改动用的基线文件' })
    })

    await reporter.step('4/6 任务标签页', async () => {
      await page.clickByText('.cc-tabs__tab', '任务')
      await page.waitForFunction(
        `document.querySelector('.cc-table tbody tr')?.textContent?.includes(${JSON.stringify(state.taskName)})`,
        { timeoutMs: 30_000, label: '任务表格' },
      )
      const tasks = await page.textContent('.cc-table')
      assert.match(tasks, /进行中/)
      reporter.fact('tasks', { task: state.taskName })
    })

    await reporter.step('5/6 体系反馈与指南', async () => {
      await page.clickByText('.cc-sidebar__item', '体系反馈')
      await page.waitForFunction('Boolean(document.querySelector(".cc-feedback"))', { timeoutMs: 30_000, label: '反馈列表' })
      const feedback = await page.textContent('.cc-feedback-list')
      assert.match(feedback, new RegExp(state.feedbackTitle))
      assert.match(feedback, /卡手/)
      assert.match(feedback, /待处理/)

      await page.clickByText('.cc-sidebar__item', '指南')
      await page.waitForFunction('document.querySelectorAll(".cc-guides__nav button").length >= 3', {
        timeoutMs: 30_000,
        label: '指南目录',
      })
      await page.waitForFunction('Boolean(document.querySelector(".cc-markdown"))', { timeoutMs: 30_000, label: '指南正文' })
      const guide = await page.textContent('.cc-markdown')
      assert.ok(guide.length > 100, '指南正文应有实际内容')
      reporter.fact('feedbackGuides', { feedback: state.feedbackId, guideLength: guide.length })
    })

    await reporter.step('6/6 连接设置只显示打码 Key 与最终诊断', async () => {
      await page.clickByText('.cc-sidebar__item', '连接设置')
      await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent === "连接设置"', {
        timeoutMs: 30_000,
        label: '连接设置页',
      })
      await page.waitForFunction(
        `document.querySelector('.cc-panel__facts')?.textContent?.includes(${JSON.stringify(maskedKey)})`,
        { timeoutMs: 30_000, label: '打码 Key 展示' },
      )
      const body = await page.bodyText()
      assert.equal(body.includes(profile.key), false, '界面不得出现明文 Key')
      assert.ok(body.includes(maskedKey), '界面应展示打码 Key')
      assert.ok(body.includes(`http://127.0.0.1:${ctx.apiPort}`), '界面应展示隔离服务器地址')

      // 后台连接在验证中确实来自租约内的真实副本。
      const processes = listProcesses()
      const consoleProcess = processes.find(entry => entry.pid === state.consolePid)
      assert.ok(consoleProcess, '控制台后台进程应仍在运行')
      const expectedConsole = path.join(
        ctx.tempDir,
        'bin',
        `eucli-cf-console${process.platform === 'win32' ? '.exe' : ''}`,
      )
      assert.equal(
        consoleProcess.path.toLowerCase(),
        expectedConsole.toLowerCase(),
        `控制台后台必须来自租约副本：${consoleProcess.path}`,
      )
      assert.equal(isProcessAlive(state.vitePid), true, 'Vite 进程应仍在运行')
      const gitviewChildren = processTree(state.serverPid, processes).filter(entry =>
        /eucli-cfd-gitview/.test(entry.path || entry.name || ''),
      )
      assert.ok(gitviewChildren.length >= 1, 'Git 标签应触发 GitView 子进程')

      assert.equal(page.diagnostics.consoleErrors.length, 0, `控制台错误：${JSON.stringify(page.diagnostics.consoleErrors)}`)
      assert.equal(page.diagnostics.pageErrors.length, 0, `未捕获异常：${JSON.stringify(page.diagnostics.pageErrors)}`)
      assert.equal(page.diagnostics.logErrors.length, 0, `error 级日志：${JSON.stringify(page.diagnostics.logErrors)}`)

      reporter.fact('connection', {
        maskedKey,
        server: `http://127.0.0.1:${ctx.apiPort}`,
        consoleProcess: consoleProcess.path,
        gitviewPids: gitviewChildren.map(item => item.pid),
        diagnostics: page.diagnostics.summary(),
      })
    })

    finished = true
    const report = reporter.finish({ ok: true })
    assert.equal(report.ok, true)
    process.stdout.write(`\n[verify-console-light] ALL PASS（${reporter.steps.filter(step => step.ok === true).length} 项）\n`)
  } finally {
    if (page) page.close()
    if (browser) {
      const port = browser.port
      await browser.close()
      try {
        await waitForPortClosed(port, { timeoutMs: 15_000, label: '无头浏览器 CDP 端口' })
      } catch (error) {
        if (finished) throw error
      }
    }
    if (!finished) reporter.fail(new Error('验证未完成'))
  }
}

const mode = process.argv[2]
if (mode === 'supervise') {
  supervise().catch(error => {
    process.stderr.write(`[verify-console-light] supervise 失败：${error.stack || error.message}\n`)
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
