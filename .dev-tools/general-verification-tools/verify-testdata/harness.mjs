#!/usr/bin/env node
// verify-testdata 的托管脚本，两种模式：
//   supervise  在租约内生成 showcase / faults 数据集，拉起隔离 eucli-cfd、真实控制台侧车与 Vite，打印 STACK_READY；
//   verify     做生成器契约自检、showcase 实机装载核对、控制台目检与故障样本负向验证，证据落 testdata-report.json。
//
// 全部子进程都在 eucli-inst 的 Job Object 内，租约结束时整棵树由内核终止。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { attachPageTarget, launchHeadlessBrowser } from '../lib/cdp.mjs'
import {
  prepareIsolatedBinaries,
  readServiceProfile,
  serveServer,
  setupServer,
  waitForServer,
} from '../lib/cfd-stack.mjs'
import { createCfCli } from '../lib/cf-client.mjs'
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
import {
  listProcesses,
  processTree,
  terminateProcessTree,
  waitForPortClosed,
} from '../lib/process-probe.mjs'
import {
  bulkSummary,
  compareFaultHashes,
  loadDataset,
  relocateFaultSample,
} from './lib/helpers.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const consoleDir = path.join(repoRoot, 'eucli-cf-console')
const generatorCli = path.join(repoRoot, '.dev-tools', 'eucli-testdata', 'cli.mjs')
const STACK_STATE = 'stack-state.json'
const REPORT = 'testdata-report.json'
const EXE = process.platform === 'win32' ? '.exe' : ''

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
    faultsPort: Number(requiredEnv('EUCLI_INST_PORT_FAULTS')),
    dataDir: requiredEnv('EUCLI_INST_DATA_DIR'),
    tempDir,
    logsDir: requiredEnv('EUCLI_INST_LOGS_DIR'),
    evidenceDir: process.env.EUCLI_INST_EVIDENCE_DIR || '',
    leaseId: process.env.EUCLI_INST_LEASE_ID || '',
    stateFile: path.join(tempDir, STACK_STATE),
  }
}

function leaseBinaries(tempDir) {
  const dir = path.join(tempDir, 'bin')
  const paths = {
    dir,
    eucliCfd: path.join(dir, `eucli-cfd${EXE}`),
    eucliCf: path.join(dir, `eucli-cf${EXE}`),
    testdata: path.join(dir, `eucli-cf-testdata${EXE}`),
    gitview: path.join(dir, `eucli-cfd-gitview${EXE}`),
    consoleBackend: path.join(dir, `eucli-cf-console${EXE}`),
  }
  for (const [key, file] of Object.entries(paths)) {
    if (key !== 'dir' && !fs.existsSync(file)) throw new Error(`租约 bin 缺少产物 ${key}：${file}`)
  }
  return paths
}

function generatorEnv(ctx) {
  return sanitizedEnv({ EUCLI_TESTDATA_BIN_DIR: path.join(ctx.tempDir, 'bin') })
}

async function runGenerator(ctx, args, { allowFailure = false, timeoutMs = 10 * 60 * 1000 } = {}) {
  return runProcess(process.execPath, [generatorCli, ...args], {
    cwd: repoRoot,
    env: generatorEnv(ctx),
    label: `eucli-testdata ${args[0]}`,
    allowFailure,
    timeoutMs,
  })
}

async function generatorJson(ctx, args, options) {
  const result = await runGenerator(ctx, args, options)
  try {
    return JSON.parse(result.stdout)
  } catch {
    throw new Error(`生成器输出不是 JSON（退出码 ${result.code}）：${result.stdout.trim() || '<空>'}\n${result.stderr.trimEnd()}`)
  }
}

function datasetPath(ctx, ...parts) {
  return path.join(ctx.dataDir, ...parts)
}

function combined(result) {
  return `${result.stdout || ''}\n${result.stderr || ''}`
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
  const viteEntry = path.join(consoleDir, 'node_modules', 'vite', 'bin', 'vite.js')
  if (!fs.existsSync(viteEntry)) {
    throw new Error(`找不到 Vite：${viteEntry}；请先在 eucli-cf-console 执行 pnpm install`)
  }

  const showcase = datasetPath(ctx, 'showcase')
  const faults = datasetPath(ctx, 'faults')
  process.stdout.write('[verify-testdata] 生成 showcase 数据集 ...\n')
  await generatorJson(ctx, ['generate', '--out', showcase, '--preset', 'showcase', '--json'])
  process.stdout.write('[verify-testdata] 生成 faults 数据集 ...\n')
  await generatorJson(ctx, ['generate', '--out', faults, '--preset', 'faults', '--json'])

  const marker = loadDataset(showcase)
  const spaceRoot = marker.serverState?.spaceRoot
  if (!spaceRoot) throw new Error('showcase 摘要缺少 serverState.spaceRoot')

  // 服务画像的端口是运行期唯一权威：装载到租约端口，Key 保持生成时的值。
  const serverData = path.join(showcase, 'server')
  const profileFile = path.join(serverData, 'service-profile.json')
  const profile = JSON.parse(fs.readFileSync(profileFile, 'utf8'))
  profile.port = ctx.apiPort
  fs.writeFileSync(profileFile, `${JSON.stringify(profile, null, 2)}\n`, 'utf8')

  fs.mkdirSync(ctx.logsDir, { recursive: true })
  const { child: server, logPath: serverLog } = serveServer({
    cfd: bins.eucliCfd,
    serverData,
    logsDir: ctx.logsDir,
    repoRoot,
    logName: 'showcase-cfd.log',
  })
  const ping = await waitForServer({ apiPort: ctx.apiPort, key: profile.key, logPath: serverLog })

  const consoleStack = await startConsoleStack({
    bins,
    consoleDir,
    serverBase: `http://127.0.0.1:${ctx.apiPort}`,
    key: profile.key,
    consoleData: datasetPath(ctx, 'console'),
    tempDir: ctx.tempDir,
    webPort: ctx.webPort,
    logsDir: ctx.logsDir,
    viteEntry,
  })

  writeJsonEvidence(ctx.tempDir, STACK_STATE, {
    showcase,
    faults,
    serverData,
    serverPid: server.pid,
    consolePid: consoleStack.backend.pid,
    vitePid: consoleStack.vite.pid,
    apiPort: ctx.apiPort,
    webPort: ctx.webPort,
    faultsPort: ctx.faultsPort,
    spaceId: marker.serverState.spaceId,
    spaceRoot,
    consoleReadyUrl: consoleStack.ready.url,
    maskedKey: `${profile.key.slice(0, 4)}${'*'.repeat(8)}`,
    ping,
  })

  for (const [label, child, log] of [
    ['隔离 eucli-cfd', server, serverLog],
    ['控制台后台', consoleStack.backend, consoleStack.consoleLog],
    ['Vite', consoleStack.vite, consoleStack.viteLog],
  ]) {
    child.once('exit', code => {
      process.stderr.write(`[verify-testdata] ${label} 提前退出（退出码 ${code}）\n${tailFile(log, 40)}\n`)
      process.exit(1)
    })
  }

  const shutdown = () => {
    for (const child of [consoleStack.vite, consoleStack.backend, server]) {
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

  process.stdout.write(`STACK_READY api=${ctx.apiPort} web=${ctx.webPort} faults=${ctx.faultsPort}\n`)
  setInterval(() => {}, 1 << 30)
}

// ---------------------------------------------------------------------------
// 生成器契约自检
// ---------------------------------------------------------------------------

async function contractSelfCheck(ctx, reporter) {
  const root = path.join(ctx.tempDir, 'contract')
  fs.rmSync(root, { recursive: true, force: true })
  fs.mkdirSync(root, { recursive: true })
  const facts = {}

  const catalog = await generatorJson(ctx, ['list', '--json'])
  assert.equal(catalog.generator, 'eucli-testdata')
  assert.equal(catalog.defaultSeed, 20261212)
  assert.deepEqual(Object.keys(catalog.presets).sort(), ['faults', 'minimal', 'showcase', 'stress'])
  for (const topic of [
    'gitview', 'adapter', 'conflict', 'manyfiles', 'huge',
    'server-state', 'dirty-worktree', 'bulk-random', 'corrupt-adapter', 'corrupt-space',
  ]) {
    assert.ok(catalog.topics[topic], `list 缺少主题 ${topic}`)
  }
  facts.catalog = { presets: Object.keys(catalog.presets), topics: Object.keys(catalog.topics) }

  // 四个预设都要有实际产物：showcase / faults 已由托管进程生成，这里核对主题集合；
  // minimal / stress 在契约自检里现场生成。
  const showcaseMarker = loadDataset(datasetPath(ctx, 'showcase'))
  assert.deepEqual(showcaseMarker.topics, ['gitview', 'adapter', 'server-state', 'dirty-worktree'])
  const faultsMarker = loadDataset(datasetPath(ctx, 'faults'))
  assert.deepEqual(faultsMarker.topics, ['corrupt-adapter', 'corrupt-space'])
  facts.presets = {
    showcase: showcaseMarker.topics,
    faults: faultsMarker.topics,
  }

  const minimal = path.join(root, 'minimal')
  await generatorJson(ctx, ['generate', '--out', minimal, '--preset', 'minimal', '--json'])
  const minimalMarker = loadDataset(minimal)
  const profile = readServiceProfile(path.join(minimal, 'server')).profile
  assert.match(profile.key, /^[0-9a-f]{64}$/, 'setup 必须生成 64 位十六进制 Key')
  assert.ok(fs.existsSync(path.join(minimal, 'upstream', 'basic', 'basic', '.git')), '基底应含最小上游仓库')
  facts.minimal = { serverPort: profile.port, upstream: minimalMarker.base.upstream.repo }

  const stressA = path.join(root, 'stress-a')
  const stressB = path.join(root, 'stress-b')
  await generatorJson(ctx, ['generate', '--out', stressA, '--preset', 'stress', '--seed', '777', '--count', '1', '--json'])
  await generatorJson(ctx, ['generate', '--out', stressB, '--preset', 'stress', '--seed', '777', '--count', '1', '--json'])
  const batchA = bulkSummary(loadDataset(stressA))
  const batchB = bulkSummary(loadDataset(stressB))
  assert.deepEqual(batchA, batchB, '同种子同规模必须生成同一份批量计划与内容')
  facts.determinism = { seed: 777, count: 1, planDigest: batchA[0].planDigest, contentDigest: batchA[0].contentDigest }

  await generatorJson(ctx, ['generate', '--out', stressA, '--append', '--topic', 'bulk-random', '--count', '1', '--json'])
  const appended = loadDataset(stressA).bulkRandom.batches
  assert.equal(appended.length, 2, '--append 应递增批次')
  assert.deepEqual(appended.map(batch => batch.batch), [1, 2])
  assert.notEqual(appended[0].planDigest, appended[1].planDigest)
  const names = appended.flatMap(batch => batch.branches.map(branch => branch.name))
  assert.equal(new Set(names).size, names.length, '追加后的分支名不得重复')
  facts.append = { batches: appended.length, branches: names }

  await generatorJson(ctx, ['generate', '--out', stressB, '--reset', '--preset', 'minimal', '--json'])
  const resetMarker = loadDataset(stressB)
  assert.equal(resetMarker.bulkRandom, null, '--reset 后不应保留旧的批量数据')
  assert.deepEqual(resetMarker.topics, [])
  facts.reset = { mode: 'minimal', topics: resetMarker.topics }

  const foreign = path.join(root, 'foreign')
  fs.mkdirSync(foreign, { recursive: true })
  fs.writeFileSync(path.join(foreign, 'keep.txt'), 'keep\n', 'utf8')
  const foreignReset = await runGenerator(ctx, ['generate', '--out', foreign, '--reset', '--preset', 'minimal'], { allowFailure: true })
  assert.equal(foreignReset.code, 2, '--reset 必须拒绝没有标记的陌生目录')
  assert.equal(fs.readFileSync(path.join(foreign, 'keep.txt'), 'utf8'), 'keep\n')
  facts.foreignReset = { code: foreignReset.code }

  const plainFile = path.join(root, 'plain.txt')
  fs.writeFileSync(plainFile, 'not a directory\n', 'utf8')
  const insideRepo = path.join(repoRoot, `tmp-testdata-invalid-${process.pid}`)
  const invalidCases = [
    { label: '空路径', args: ['generate', '--out', '', '--preset', 'minimal'] },
    { label: '源码仓库根', args: ['generate', '--out', repoRoot, '--preset', 'minimal'] },
    { label: '源码树内部', args: ['generate', '--out', insideRepo, '--preset', 'minimal'] },
    { label: '已存在普通文件', args: ['generate', '--out', plainFile, '--preset', 'minimal'] },
    { label: '互斥参数', args: ['generate', '--out', path.join(root, 'never'), '--append', '--reset'] },
    { label: '未知主题', args: ['generate', '--out', path.join(root, 'never'), '--topic', 'not-a-topic'] },
    { label: '计数越界', args: ['generate', '--out', path.join(root, 'never'), '--count', '0'] },
  ]
  for (const item of invalidCases) {
    const result = await runGenerator(ctx, item.args, { allowFailure: true })
    assert.equal(result.code, 2, `${item.label} 必须以退出码 2 拒绝`)
  }
  assert.equal(fs.existsSync(insideRepo), false, '被拒绝的源码树内部路径不得被创建')
  facts.invalidPaths = invalidCases.map(item => item.label)

  reporter.fact('contract', facts)
}

// ---------------------------------------------------------------------------
// showcase 装载后的 CLI 核对
// ---------------------------------------------------------------------------

async function verifyShowcaseCli(ctx, state) {
  const marker = loadDataset(state.showcase)
  const serverState = marker.serverState
  assert.ok(serverState, 'showcase 摘要必须包含 serverState')
  const profile = readServiceProfile(state.serverData).profile
  assert.equal(profile.port, ctx.apiPort)
  const clientConfig = path.join(ctx.tempDir, 'showcase-client.toml')
  const cli = createCfCli({ cf: path.join(ctx.tempDir, 'bin', `eucli-cf${EXE}`), configPath: clientConfig, cwd: repoRoot })
  await cli.configure(`http://127.0.0.1:${ctx.apiPort}`, profile.key)

  const spaces = await cli.json(['space', 'list'])
  assert.equal(spaces.length, 1, 'showcase 数据集应恰好登记一个开发空间')
  assert.equal(spaces[0].id, serverState.spaceId, 'space list 必须包含生成的空间')
  const status = await cli.json(['status', '--space', serverState.spaceId])
  assert.equal(status.id, serverState.spaceId)
  assert.equal(status.mainBranch, 'main')
  assert.deepEqual(status.problems, [])
  assert.deepEqual(
    status.branches.map(branch => branch.name).sort(),
    serverState.branches.map(branch => branch.name).sort(),
  )
  for (const branch of serverState.branches) {
    const actual = status.branches.find(item => item.name === branch.name)
    assert.ok(actual, `status 缺少分支 ${branch.name}`)
    const expectedPorts = [...branch.ports].sort((a, b) => a.name.localeCompare(b.name))
    assert.deepEqual(actual.ports, expectedPorts, `分支 ${branch.name} 的端口与摘要不一致`)
  }

  const prs = await cli.json(['pr', 'list', '--status', 'all', '--space', serverState.spaceId])
  assert.deepEqual(
    prs.items.map(item => `${item.id}:${item.status}:${item.title}`).sort(),
    serverState.prs.map(item => `${item.id}:${item.status}:${item.title}`).sort(),
  )
  const openPrs = await cli.json(['pr', 'list', '--status', 'open', '--space', serverState.spaceId])
  assert.equal(openPrs.items.length, serverState.prs.filter(item => item.status === 'open').length)

  const tasks = await cli.json(['task', 'list', '--status', 'all', '--space', serverState.spaceId])
  assert.deepEqual(tasks.tasks.map(item => item.name).sort(), serverState.tasks.map(item => item.name).sort())

  const feedback = await cli.json(['feedback', 'list', '--status', 'all'])
  const expectedFeedback = serverState.feedbacks.map(item => `${item.id}:${item.status}:${item.title}`).sort()
  const actualFeedback = feedback.items
    .filter(item => serverState.feedbacks.some(expected => expected.id === item.id))
    .map(item => `${item.id}:${item.status}:${item.title}`)
    .sort()
  assert.deepEqual(actualFeedback, expectedFeedback)

  return { marker, status, prs, tasks, feedback }
}

// ---------------------------------------------------------------------------
// 控制台目检
// ---------------------------------------------------------------------------

async function verifyConsole(ctx, reporter, state, fixture) {
  const serverState = fixture.marker.serverState
  const maskedKey = `${readServiceProfile(state.serverData).profile.key.slice(0, 4)}${'*'.repeat(8)}`
  const baseUrl = `http://127.0.0.1:${ctx.webPort}`
  const browser = await launchHeadlessBrowser({
    userDataDir: path.join(ctx.tempDir, 'browser-profile'),
    logPath: path.join(ctx.logsDir, 'browser.log'),
  })
  let page
  try {
    page = await attachPageTarget({ port: browser.port })
    await page.navigate(`${baseUrl}/`, { timeoutMs: 45_000 })
    await page.waitForFunction('Boolean(document.querySelector(".cc-shell"))', {
      timeoutMs: 45_000,
      label: '控制台外壳挂载（侧车连接成功）',
    })
    await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent?.includes("开发空间")', {
      timeoutMs: 30_000,
      label: '总览页标题',
    })
    const spaceName = serverState.spaceRoot.split('/').pop()
    await page.waitForFunction(
      `document.querySelector('.cc-card__name')?.textContent === ${JSON.stringify(spaceName)}`,
      { timeoutMs: 30_000, label: `总览页出现 ${spaceName}` },
    )

    await page.clickSelector('.cc-card__body')
    const branchCount = serverState.branches.length
    const openCount = serverState.prs.filter(item => item.status === 'open').length
    await page.waitForFunction(
      `document.querySelector(".cc-tabs")?.textContent?.includes("分支（${branchCount}）") && document.querySelector(".cc-tabs")?.textContent?.includes("PR（${openCount}）")`,
      { timeoutMs: 30_000, label: '空间页签数量加载完成' },
    )

    const branchTable = await page.textContent('.cc-table')
    for (const branch of serverState.branches) assert.ok(branchTable.includes(branch.name), `分支表缺少 ${branch.name}`)
    assert.match(branchTable, /pr-001/)

    await page.clickByText('.cc-tabs__tab', 'PR（')
    for (const pr of serverState.prs) {
      const filter = { open: '待处理', merged: '已合并', closed: '已关闭' }[pr.status]
      await page.clickByText('.cc-segmented__item', `${filter} (`)
      await page.waitForFunction(
        `document.querySelector('.cc-pr-list')?.textContent?.includes(${JSON.stringify(pr.title)})`,
        { timeoutMs: 30_000, label: `PR 过滤 ${filter} 下的 ${pr.id}` },
      )
    }
    await page.clickByText('.cc-segmented__item', '全部 (')
    await page.waitForFunction(
      `document.querySelectorAll('.cc-pr-card').length === ${serverState.prs.length}`,
      { timeoutMs: 30_000, label: '全部 PR 卡片' },
    )
    const prList = await page.textContent('.cc-pr-list')
    for (const pr of serverState.prs) {
      assert.ok(prList.includes(pr.id), `PR 列表缺少 ${pr.id}`)
      assert.ok(prList.includes(pr.title), `PR 列表缺少 ${pr.title}`)
    }

    const dirty = fixture.marker.dirtyWorktree
    assert.ok(dirty, 'showcase 必须包含 dirtyWorktree')
    await page.clickByText('.cc-tabs__tab', 'Git')
    await page.waitForFunction('Boolean(document.querySelector(".cc-git-tab"))', { timeoutMs: 30_000, label: 'Git 标签页' })
    await page.setSelectValue('.cc-git__picker select', dirty.branch)
    await page.waitForFunction(
      'document.querySelector(".cc-git-changes__title")?.textContent?.includes("已暂存")',
      { timeoutMs: 30_000, label: '已暂存分组' },
    )
    for (const file of dirty.unstaged.slice(0, 3)) {
      await page.waitForFunction(
        `[...document.querySelectorAll('.cc-git-history__file')].some(node => node.textContent.includes(${JSON.stringify(file)}))`,
        { timeoutMs: 30_000, label: `未暂存文件 ${file}` },
      )
    }
    await page.clickByText('.cc-git-history__file', dirty.unstaged[0])
    await page.waitForFunction(
      'Boolean(document.querySelector(".cc-git__main .cc-git-codeview, .cc-git__main .cc-git-diff"))',
      { timeoutMs: 30_000, label: '未暂存改动 diff' },
    )

    await page.clickByText('.cc-segmented__item', '提交历史')
    await page.waitForFunction('Boolean(document.querySelector(".cc-git-history__list li"))', {
      timeoutMs: 30_000,
      label: '提交历史列表',
    })
    const history = await page.textContent('.cc-git-history__list')
    assert.match(history, /准备未提交改动用的基线文件/)
    assert.match(history, /演示：沙箱分支的起步提交/)
    await page.clickSelector('.cc-git-history__item')
    await page.waitForFunction('Boolean(document.querySelector(".cc-git-history__files"))', {
      timeoutMs: 30_000,
      label: '提交文件清单',
    })
    await page.clickSelector('.cc-git-history__files .cc-git-history__file')
    await page.waitForFunction('Boolean(document.querySelector(".cc-git-commit-detail"))', {
      timeoutMs: 30_000,
      label: '提交详情',
    })

    // Git 标签的数据必须真的经过 eucli-cfd 的后代 GitView 子进程，且来自租约副本。
    const leaseBin = path.join(ctx.tempDir, 'bin').toLowerCase()
    const gitviewPids = processTree(state.serverPid).filter(entry =>
      /eucli-cfd-gitview/.test(entry.path || entry.name || ''),
    )
    assert.ok(gitviewPids.length >= 1, 'Git 标签应触发 GitView 子进程')
    assert.equal(
      gitviewPids.every(entry => entry.path.toLowerCase().startsWith(leaseBin)),
      true,
      'GitView 必须来自租约内的隔离副本',
    )

    await page.clickByText('.cc-tabs__tab', '任务')
    await page.waitForFunction(
      `document.querySelector('.cc-table tbody tr')?.textContent?.includes(${JSON.stringify(serverState.tasks[0].name)})`,
      { timeoutMs: 30_000, label: '任务表格' },
    )
    const tasks = await page.textContent('.cc-table')
    for (const task of serverState.tasks) assert.ok(tasks.includes(task.name), `任务表缺少 ${task.name}`)
    assert.match(tasks, /进行中/)

    await page.clickByText('.cc-sidebar__item', '体系反馈')
    await page.waitForFunction('Boolean(document.querySelector(".cc-feedback"))', { timeoutMs: 30_000, label: '反馈列表' })
    await page.clickByText('.cc-segmented__item', '全部')
    await page.waitForFunction(
      `document.querySelectorAll('.cc-feedback').length === ${serverState.feedbacks.length}`,
      { timeoutMs: 30_000, label: '全部反馈' },
    )
    const feedback = await page.textContent('.cc-feedback-list')
    for (const item of serverState.feedbacks) assert.ok(feedback.includes(item.title), `反馈列表缺少 ${item.title}`)
    assert.match(feedback, /卡手/)
    assert.match(feedback, /想法/)
    assert.match(feedback, /缺陷/)
    assert.match(feedback, /已解决/)
    assert.match(feedback, /已驳回/)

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
    assert.equal(body.includes(readServiceProfile(state.serverData).profile.key), false, '界面不得出现明文 Key')
    assert.ok(body.includes(maskedKey), '界面应展示打码 Key')
    assert.ok(body.includes(`http://127.0.0.1:${ctx.apiPort}`), '界面应展示隔离服务器地址')

    assert.equal(page.diagnostics.consoleErrors.length, 0, `控制台错误：${JSON.stringify(page.diagnostics.consoleErrors)}`)
    assert.equal(page.diagnostics.pageErrors.length, 0, `未捕获异常：${JSON.stringify(page.diagnostics.pageErrors)}`)
    assert.equal(page.diagnostics.logErrors.length, 0, `error 级日志：${JSON.stringify(page.diagnostics.logErrors)}`)

    reporter.fact('console', {
      space: serverState.spaceRoot,
      branches: serverState.branches.length,
      prs: serverState.prs.map(item => `${item.id}:${item.status}`),
      dirty: { staged: dirty.staged.length, unstaged: dirty.unstaged.length },
      gitviewPids: gitviewPids.map(entry => entry.pid),
      diagnostics: page.diagnostics.summary(),
    })
  } finally {
    if (page) page.close()
    const port = browser.port
    await browser.close()
    await waitForPortClosed(port, { timeoutMs: 15_000, label: '无头浏览器 CDP 端口' })
  }
}

// ---------------------------------------------------------------------------
// 故障样本负向验证
// ---------------------------------------------------------------------------

async function verifyFaults(ctx, reporter, state) {
  const faultsRoot = state.faults
  const marker = loadDataset(faultsRoot)
  assert.ok(marker.faults, 'faults 摘要必须包含 faults')
  const samplesFile = path.join(faultsRoot, 'faults', 'samples.json')
  const samples = JSON.parse(fs.readFileSync(samplesFile, 'utf8'))
  const before = compareFaultHashes(path.join(faultsRoot, 'faults'), samples.files)
  assert.equal(before.ok, true, `故障样本在验证前已被篡改：${JSON.stringify(before)}`)

  const faultManifest = JSON.parse(
    fs.readFileSync(path.join(faultsRoot, marker.faults.corruptSpace.manifest), 'utf8'),
  )
  const workRoot = path.join(ctx.tempDir, 'faults-work', 'corrupt-space')
  fs.rmSync(path.dirname(workRoot), { recursive: true, force: true })
  const relocated = relocateFaultSample({
    sampleRoot: path.join(faultsRoot, marker.faults.corruptSpace.root),
    workRoot,
    port: ctx.faultsPort,
    spaces: faultManifest.spaces,
  })

  const profileFile = path.join(relocated.serverData, 'service-profile.json')
  const profile = JSON.parse(fs.readFileSync(profileFile, 'utf8'))
  fs.mkdirSync(ctx.logsDir, { recursive: true })
  const { child: server, logPath } = serveServer({
    cfd: path.join(ctx.tempDir, 'bin', `eucli-cfd${EXE}`),
    serverData: relocated.serverData,
    logsDir: ctx.logsDir,
    repoRoot,
    logName: 'fault-space-cfd.log',
  })
  const negative = { rejections: [] }
  try {
    await waitForServer({ apiPort: ctx.faultsPort, key: profile.key, logPath })
    const cli = createCfCli({
      cf: path.join(ctx.tempDir, 'bin', `eucli-cf${EXE}`),
      configPath: path.join(ctx.tempDir, 'fault-space-client.toml'),
      cwd: repoRoot,
    })
    await cli.configure(`http://127.0.0.1:${ctx.faultsPort}`, profile.key)

    const spaces = await cli.json(['space', 'list'])
    assert.equal(spaces.length, faultManifest.spaces.length, '损坏空间样本必须整体可装载')

    const brokenConfig = faultManifest.spaces.find(space => space.role === 'broken-config')
    const brokenConfigStatus = await cli.run(['status', '--space', brokenConfig.spaceId], { allowFailure: true })
    assert.notEqual(brokenConfigStatus.code, 0, '损坏空间配置必须被拒绝')
    assert.ok(combined(brokenConfigStatus).includes(brokenConfig.expect), `损坏配置错误应包含「${brokenConfig.expect}」`)
    negative.rejections.push({ role: 'broken-config', code: brokenConfigStatus.code })

    const brokenLedger = faultManifest.spaces.find(space => space.role === 'broken-ledger')
    const brokenLedgerList = await cli.run(
      ['pr', 'list', '--status', 'all', '--space', brokenLedger.spaceId],
      { allowFailure: true },
    )
    assert.notEqual(brokenLedgerList.code, 0, '损坏 PR 账本必须被拒绝')
    assert.ok(combined(brokenLedgerList).includes(brokenLedger.expect), `损坏账本错误应包含「${brokenLedger.expect}」`)
    negative.rejections.push({ role: 'broken-ledger', code: brokenLedgerList.code })

    const healthy = faultManifest.spaces.find(space => space.role === 'healthy')
    const readHealthy = async () => {
      const status = await cli.json(['status', '--space', healthy.spaceId])
      assert.deepEqual(status.branches.map(branch => branch.name).sort(), healthy.branches)
      const prs = await cli.json(['pr', 'list', '--status', 'all', '--space', healthy.spaceId])
      assert.deepEqual(prs.items.map(item => item.id).sort(), healthy.prs)
      const tasks = await cli.json(['task', 'list', '--status', 'all', '--space', healthy.spaceId])
      assert.deepEqual(tasks.tasks.map(item => item.name).sort(), healthy.tasks)
      const feedback = await cli.json(['feedback', 'list', '--status', 'all'])
      assert.ok(feedback.items.some(item => healthy.feedbacks.includes(item.id)))
      return { branches: status.branches.length, prs: prs.items.length }
    }
    const healthyBefore = await readHealthy()
    const healthyAfter = await readHealthy()
    negative.healthy = { before: healthyBefore, after: healthyAfter }
  } finally {
    terminateProcessTree(server.pid)
    await waitForPortClosed(ctx.faultsPort, { timeoutMs: 15_000, label: '损坏空间样本 API 端口' })
    if (fs.existsSync(logPath)) reporter.fact('faultSpaceLog', tailFile(logPath, 5))
  }

  // 损坏适配器：在一个全新的隔离服务端上装载，失败时不得留下分支。
  const negativeData = path.join(ctx.tempDir, 'negative-server')
  fs.rmSync(negativeData, { recursive: true, force: true })
  await setupServer({
    cfd: path.join(ctx.tempDir, 'bin', `eucli-cfd${EXE}`),
    serverData: negativeData,
    apiPort: ctx.faultsPort,
    repoRoot,
  })
  const negativeProfile = readServiceProfile(negativeData).profile
  const negativeServer = serveServer({
    cfd: path.join(ctx.tempDir, 'bin', `eucli-cfd${EXE}`),
    serverData: negativeData,
    logsDir: ctx.logsDir,
    repoRoot,
    logName: 'fault-adapter-cfd.log',
  })
  try {
    await waitForServer({ apiPort: ctx.faultsPort, key: negativeProfile.key, logPath: negativeServer.logPath })
    const cli = createCfCli({
      cf: path.join(ctx.tempDir, 'bin', `eucli-cf${EXE}`),
      configPath: path.join(ctx.tempDir, 'fault-adapter-client.toml'),
      cwd: repoRoot,
    })
    await cli.configure(`http://127.0.0.1:${ctx.faultsPort}`, negativeProfile.key)
    const spacesParent = path.join(ctx.tempDir, 'negative-spaces')
    fs.mkdirSync(spacesParent, { recursive: true })

    for (const variant of marker.faults.corruptAdapter.variants) {
      const repo = path.join(faultsRoot, ...variant.repo.split('/'))
      const registration = await cli.json(['init', repo], { cwd: spacesParent })
      const opened = await cli.run(
        ['branch', 'new', '001-probe/probe', '--space', registration.id],
        { allowFailure: true },
      )
      assert.notEqual(opened.code, 0, `损坏适配器 ${variant.name} 必须被拒绝`)
      assert.ok(combined(opened).includes(variant.expect), `损坏适配器 ${variant.name} 错误应包含「${variant.expect}」`)
      const status = await cli.json(['status', '--space', registration.id])
      assert.deepEqual(status.branches, [], `损坏适配器 ${variant.name} 不得留下分支`)
      negative.rejections.push({ role: `corrupt-adapter:${variant.name}`, code: opened.code })
    }

    // 健康对照：同一服务端在连续拒收后仍能正常开分支。
    const control = await cli.json(['init', path.join(state.showcase, 'upstream', 'basic', 'basic')], {
      cwd: spacesParent,
    })
    const controlBranch = await cli.json(['branch', 'new', '001-control/probe', '--space', control.id])
    assert.equal(controlBranch.branch, '001-control/probe')
    const controlStatus = await cli.json(['status', '--space', control.id])
    assert.deepEqual(controlStatus.branches.map(branch => branch.name), ['001-control/probe'])
    negative.healthyControl = { spaceId: control.id, branch: controlBranch.branch }
  } finally {
    terminateProcessTree(negativeServer.child.pid)
    await waitForPortClosed(ctx.faultsPort, { timeoutMs: 15_000, label: '负向验证 API 端口' })
  }

  const after = compareFaultHashes(path.join(faultsRoot, 'faults'), samples.files)
  assert.equal(after.ok, true, `故障样本被验证过程篡改：${JSON.stringify(after)}`)
  negative.sha256 = { files: after.count, ok: after.ok }

  // 故障验证不得波及 showcase 的正常空间。
  const profile2 = readServiceProfile(state.serverData).profile
  const cli2 = createCfCli({
    cf: path.join(ctx.tempDir, 'bin', `eucli-cf${EXE}`),
    configPath: path.join(ctx.tempDir, 'showcase-recheck.toml'),
    cwd: repoRoot,
  })
  await cli2.configure(`http://127.0.0.1:${ctx.apiPort}`, profile2.key)
  const status = await cli2.json(['status', '--space', state.spaceId])
  assert.equal(status.problems.length, 0)
  negative.showcaseIntact = { spaceId: state.spaceId, branches: status.branches.length }

  reporter.fact('faults', negative)
  return negative
}

// ---------------------------------------------------------------------------
// verify
// ---------------------------------------------------------------------------

async function verify() {
  const ctx = leaseContext()
  const state = readJsonIfExists(ctx.stateFile)
  if (!state) throw new Error(`缺少托管状态文件：${ctx.stateFile}`)
  const bins = leaseBinaries(ctx.tempDir)
  const reporter = new Reporter('verify-testdata', { evidenceDir: ctx.evidenceDir })
  let finished = false
  try {
    await reporter.step('1/4 生成器契约自检（清单、预设、确定性、追加、重置、路径防线）', async () => {
      await contractSelfCheck(ctx, reporter)
    })

    let fixture
    await reporter.step('2/4 showcase 装载后的 CLI 数据一致性', async () => {
      fixture = await verifyShowcaseCli(ctx, state)
      reporter.fact('showcaseCli', {
        spaceId: fixture.marker.serverState.spaceId,
        branches: fixture.status.branches.length,
        prs: fixture.prs.items.length,
        tasks: fixture.tasks.tasks.length,
      })
    })

    await reporter.step('3/4 控制台页面完整展示数据，Key 仅打码，0 console error / 0 pageerror', async () => {
      await verifyConsole(ctx, reporter, state, fixture)
    })

    await reporter.step('4/4 故障样本负向验证与 SHA256 零篡改', async () => {
      await verifyFaults(ctx, reporter, state)
    })

    finished = true
    const okReport = reporter.finish({ ok: true, lease: { id: ctx.leaseId, ports: { api: ctx.apiPort, web: ctx.webPort, faults: ctx.faultsPort } } })
    writeJsonEvidence(ctx.evidenceDir || ctx.dataDir, REPORT, {
      ...okReport,
      showcase: {
        out: state.showcase,
        spaceId: state.spaceId,
        spaceRoot: state.spaceRoot,
        branches: fixture.status.branches.length,
        prs: fixture.prs.items.length,
        tasks: fixture.tasks.tasks.length,
      },
      binaries: {
        dir: bins.dir,
        leaseProcesses: listProcesses().filter(entry => entry.path.toLowerCase().startsWith(bins.dir.toLowerCase())).map(entry => entry.pid),
      },
    })
    process.stdout.write(`\n[verify-testdata] ALL PASS（${reporter.steps.filter(step => step.ok === true).length} 项）\n`)
  } finally {
    if (!finished) {
      const failed = reporter.finish({ ok: false, error: '验证未完成' })
      writeJsonEvidence(ctx.evidenceDir || ctx.dataDir, REPORT, failed)
    }
  }
}

const mode = process.argv[2]
if (mode === 'supervise') {
  supervise().catch(error => {
    process.stderr.write(`[verify-testdata] supervise 失败：${error.stack || error.message}\n`)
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
