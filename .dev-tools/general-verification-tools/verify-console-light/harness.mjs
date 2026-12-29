#!/usr/bin/env node
// verify-console-light 的托管脚本，两种模式：
//   supervise  在租约内起隔离 eucli-rdd、登记双形态仓库（dev-space + 普通仓库）、拉起真实控制台后台与 Vite；
//   verify     用无头 Chromium/Edge 经原生 CDP 走完总览、分支表、只读 Git 视图与连接设置。
//
// 全部子进程都在 eucli-inst 的 Job Object 内，租约结束时整棵树由内核终止。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { launchHeadlessBrowser, attachPageTarget } from '../lib/cdp.mjs'
import {
  prepareIsolatedBinaries,
  readServiceProfile,
  startServerStack,
} from '../lib/rdd-stack.mjs'
import { createRdCli, gitOutput } from '../lib/rd-client.mjs'
import { startConsoleStack } from '../lib/console-stack.mjs'
import {
  assertRepoRoot,
  readJsonIfExists,
  Reporter,
  repoRootFrom,
  runProcess,
  sanitizedEnv,
  setExitCodeFrom,
  tailFile,
  writeJsonEvidence,
} from '../lib/runtime.mjs'
import { isProcessAlive, listProcesses, processTree, waitForPortClosed } from '../lib/process-probe.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const consoleDir = path.join(repoRoot, 'eucli-repodesk-desktop')
const STACK_STATE = 'stack-state.json'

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
  }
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
    cfd: bins.eucliRdd,
    serverData,
    apiPort: ctx.apiPort,
    logsDir: ctx.logsDir,
    repoRoot,
  })

  const spacesParent = path.join(ctx.dataDir, 'spaces')
  fs.mkdirSync(spacesParent, { recursive: true })
  const clientConfig = path.join(ctx.tempDir, 'client.toml')
  const cli = createRdCli({ cf: bins.eucliRd, configPath: clientConfig, cwd: repoRoot })
  await cli.configure(stack.base, stack.profile.key)

  const fixture = await runProcess(
    bins.testdata,
    ['build', '-out', path.join(ctx.tempDir, 'fixture'), '-scenario', 'gitview', '-branches', '1'],
    { cwd: repoRoot, env: sanitizedEnv(), label: 'eucli-rd-testdata build', timeoutMs: 120_000 },
  )
  const fixtureInfo = JSON.parse(fixture.stdout)

  // 1. 构造零配置 dev-space（主仓库 + 关联工作树 + 未检出本地分支）
  const spaceDir = path.join(spacesParent, 'gitview-dev-space')
  const mainRepo = path.join(spaceDir, 'gitview')
  const branch = 'feat/console-demo'
  const uncheckedBranch = 'archive/ref-only'
  const worktree = path.join(spaceDir, 'worktrees', 'feat-console-demo')
  fs.mkdirSync(path.join(spaceDir, 'worktrees'), { recursive: true })
  await gitOutput(['clone', '-q', fixtureInfo.repo, mainRepo], { cwd: repoRoot })
  await gitOutput(['-C', mainRepo, 'config', 'core.autocrlf', 'false'], { cwd: repoRoot })
  await gitOutput(['-C', mainRepo, 'worktree', 'add', '-q', '-b', branch, worktree, 'HEAD'], { cwd: repoRoot })
  await gitOutput(['-C', mainRepo, 'branch', uncheckedBranch, 'HEAD'], { cwd: repoRoot })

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
    label: 'eucli-rd-testdata dirty',
    timeoutMs: 120_000,
  })

  // 2. 构造普通本地 Git 仓库
  const ordinaryDir = path.join(spacesParent, 'ordinary-repo')
  await gitOutput(['clone', '-q', fixtureInfo.repo, ordinaryDir], { cwd: repoRoot })

  const registration = await cli.json(['space', 'register', spaceDir])
  const ordinaryReg = await cli.json(['space', 'register', ordinaryDir])

  const consoleData = path.join(ctx.dataDir, 'console')
  const consoleStack = await startConsoleStack({
    bins,
    consoleDir,
    serverBase: stack.base,
    key: stack.profile.key,
    consoleData,
    tempDir: ctx.tempDir,
    webPort: ctx.webPort,
    logsDir: ctx.logsDir,
    viteEntry: path.join(consoleDir, 'node_modules', 'vite', 'bin', 'vite.js'),
  })

  for (const [label, child, log] of [
    ['控制台后台', consoleStack.backend, consoleStack.consoleLog],
    ['Vite', consoleStack.vite, consoleStack.viteLog],
  ]) {
    child.once('exit', code => {
      process.stderr.write(`[verify-console-light] ${label} 提前退出（退出码 ${code}）\n${tailFile(log, 40)}\n`)
      process.exit(1)
    })
  }

  writeJsonEvidence(ctx.tempDir, STACK_STATE, {
    serverPid: stack.child.pid,
    consolePid: consoleStack.backend.pid,
    vitePid: consoleStack.vite.pid,
    apiPort: ctx.apiPort,
    webPort: ctx.webPort,
    spaceId: registration.id,
    spaceRoot: registration.root,
    spaceName: path.basename(registration.root),
    ordinaryId: ordinaryReg.id,
    ordinaryName: path.basename(ordinaryReg.root),
    branch,
    uncheckedBranch,
    worktree,
    consoleData,
    consoleReadyUrl: consoleStack.ready.url,
  })

  const shutdown = () => {
    for (const child of [consoleStack.vite, consoleStack.backend, stack.child]) {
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
    await reporter.step('1/4 无头浏览器与总览页（双形态卡片）', async () => {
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
      await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent?.includes("仓库与开发空间")', {
        timeoutMs: 30_000,
        label: '总览页标题',
      })
      await page.waitForFunction(
        `document.querySelectorAll('.cc-card').length === 2`,
        { timeoutMs: 30_000, label: '总览页出现两张登记卡片' },
      )
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-card__footer")].every(node => node.textContent.includes("主分支"))',
        { timeoutMs: 30_000, label: '卡片状态就绪' },
      )
      const overview = await page.textContent('.cc-content')
      assert.ok(overview.includes(state.spaceName), '总览应包含开发空间名')
      assert.ok(overview.includes(state.ordinaryName), '总览应包含普通仓库名')
      assert.match(overview, /开发空间/)
      assert.match(overview, /Git 仓库/)
      reporter.fact('overview', { devSpace: state.spaceName, ordinaryRepo: state.ordinaryName, url: baseUrl })
    })

    await reporter.step('2/5 空间详情与分支/工作树表', async () => {
      await page.clickByText('.cc-card__body', state.spaceName)
      await page.waitForFunction(
        'document.querySelectorAll(".cc-tabs__tab").length === 3',
        { timeoutMs: 30_000, label: '空间详情含分支、Git 与文件三个页签' },
      )
      const tabs = await page.textContent('.cc-tabs')
      assert.match(tabs, /分支/)
      assert.match(tabs, /Git/)
      assert.match(tabs, /文件/)

      await page.waitForFunction(
        `document.querySelector('.cc-table')?.textContent?.includes(${JSON.stringify(state.branch)})`,
        { timeoutMs: 30_000, label: '分支表出现工作树分支' },
      )
      const branches = await page.textContent('.cc-table')
      assert.ok(branches.includes(state.branch))
      assert.ok(branches.includes(state.uncheckedBranch))
      assert.match(branches, /已检出/)
      assert.match(branches, /仅本地分支/)
      assert.match(branches, /查看文件/)
      reporter.fact('branches', { branch: state.branch, uncheckedBranch: state.uncheckedBranch })
    })

    await reporter.step('3/5 只读 Git 视图（改动、提交历史与未检出分支）', async () => {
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
        { timeoutMs: 30_000, label: '选中文件的 diff 渲染' },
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

      // 切到未检出本地分支：自动切至提交历史并显示提示。
      await page.setSelectValue('.cc-git__picker select', state.uncheckedBranch)
      await page.waitForFunction('Boolean(document.querySelector(".cc-git-history__list li"))', {
        timeoutMs: 30_000,
        label: '未检出分支提交历史',
      })
      reporter.fact('git', { branch: state.branch, uncheckedBranch: state.uncheckedBranch })
    })

    await reporter.step('4/5 只读文件目录树与预览（空间根目录、工作树与未检出分支快照）', async () => {
      await page.clickByText('.cc-tabs__tab', '文件')
      await page.waitForFunction('Boolean(document.querySelector(".cc-files-tab"))', {
        timeoutMs: 30_000,
        label: '文件标签页',
      })
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "worktrees")',
        { timeoutMs: 30_000, label: '空间根目录列出 worktrees' },
      )
      await page.setSelectValue('.cc-files-bar__picker select', `target:${state.branch}`)
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "notes")',
        { timeoutMs: 30_000, label: '工作树目录列出 notes' },
      )
      await page.clickByText('.cc-files-tree__row', 'notes')
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "feature.md")',
        { timeoutMs: 30_000, label: '展开 notes 看到 feature.md' },
      )
      await page.clickByText('.cc-files-tree__row', 'feature.md')
      await page.waitForFunction(
        'document.querySelector(".cc-files-code")?.textContent?.includes("演示分支")',
        { timeoutMs: 30_000, label: '预览工作树实时文本文件' },
      )
      // 切到未检出本地分支：应切换为 Git 快照模式。
      await page.setSelectValue('.cc-files-bar__picker select', `target:${state.uncheckedBranch}`)
      await page.waitForFunction(
        'document.querySelector(".cc-files-bar")?.textContent?.includes("Git 快照")',
        { timeoutMs: 30_000, label: '未检出分支显示 Git 快照标记' },
      )
      reporter.fact('files', { branch: state.branch, uncheckedBranch: state.uncheckedBranch })
    })

    await reporter.step('5/5 连接设置只显示打码 Key 与最终诊断', async () => {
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

      const processes = listProcesses()
      const consoleProcess = processes.find(entry => entry.pid === state.consolePid)
      assert.ok(consoleProcess, '控制台后台进程应仍在运行')
      const expectedConsole = path.join(
        ctx.tempDir,
        'bin',
        `eucli-repodesk-desktop${process.platform === 'win32' ? '.exe' : ''}`,
      )
      assert.equal(
        consoleProcess.path.toLowerCase(),
        expectedConsole.toLowerCase(),
        `控制台后台必须来自租约副本：${consoleProcess.path}`,
      )
      assert.equal(isProcessAlive(state.vitePid), true, 'Vite 进程应仍在运行')
      const gitviewChildren = processTree(state.serverPid, processes).filter(entry =>
        /eucli-rdd-gitview/.test(entry.path || entry.name || ''),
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
