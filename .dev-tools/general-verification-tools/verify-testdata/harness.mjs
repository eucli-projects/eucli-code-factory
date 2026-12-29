#!/usr/bin/env node
// verify-testdata 的托管脚本，两种模式：
//   supervise  在租约内生成 showcase / faults 数据集，拉起隔离 eucli-rdd、真实控制台侧车与 Vite，打印 STACK_READY；
//   verify     做生成器契约自检、showcase 实机装载核对、控制台目检与故障样本负向验证，证据落 testdata-report.json。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { attachPageTarget, launchHeadlessBrowser } from '../lib/cdp.mjs'
import {
  prepareIsolatedBinaries,
  readServiceProfile,
  serveServer,
  waitForServer,
} from '../lib/rdd-stack.mjs'
import { createRdCli } from '../lib/rd-client.mjs'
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
const consoleDir = path.join(repoRoot, 'eucli-repodesk-desktop')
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
    eucliRdd: path.join(dir, `eucli-rdd${EXE}`),
    eucliRd: path.join(dir, `eucli-rd${EXE}`),
    testdata: path.join(dir, `eucli-rd-testdata${EXE}`),
    gitview: path.join(dir, `eucli-rdd-gitview${EXE}`),
    consoleBackend: path.join(dir, `eucli-repodesk-backend${EXE}`),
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
    throw new Error(`找不到 Vite：${viteEntry}；请先在 eucli-repodesk-desktop 执行 pnpm install`)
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

  const serverData = path.join(showcase, 'server')
  const profileFile = path.join(serverData, 'service-profile.json')
  const profile = JSON.parse(fs.readFileSync(profileFile, 'utf8'))
  profile.port = ctx.apiPort
  fs.writeFileSync(profileFile, `${JSON.stringify(profile, null, 2)}\n`, 'utf8')

  fs.mkdirSync(ctx.logsDir, { recursive: true })
  const { child: server, logPath: serverLog } = serveServer({
    cfd: bins.eucliRdd,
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
    ['隔离 eucli-rdd', server, serverLog],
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
  for (const topic of ['gitview', 'conflict', 'manyfiles', 'huge', 'server-state', 'dirty-worktree', 'bulk-random', 'corrupt-space']) {
    assert.ok(catalog.topics[topic], `list 缺少主题 ${topic}`)
  }
  facts.catalog = { presets: Object.keys(catalog.presets), topics: Object.keys(catalog.topics) }

  const showcaseMarker = loadDataset(datasetPath(ctx, 'showcase'))
  assert.deepEqual(showcaseMarker.topics, ['gitview', 'server-state', 'dirty-worktree'])
  const faultsMarker = loadDataset(datasetPath(ctx, 'faults'))
  assert.deepEqual(faultsMarker.topics, ['corrupt-space'])
  facts.presets = { showcase: showcaseMarker.topics, faults: faultsMarker.topics }

  const minimal = path.join(root, 'minimal')
  await generatorJson(ctx, ['generate', '--out', minimal, '--preset', 'minimal', '--json'])
  const minimalMarker = loadDataset(minimal)
  const profile = readServiceProfile(path.join(minimal, 'server')).profile
  assert.match(profile.key, /^[0-9a-f]{64}$/)
  assert.ok(fs.existsSync(path.join(minimal, 'upstream', 'basic', 'basic', '.git')))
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
  assert.equal(resetMarker.bulkRandom, null)
  assert.deepEqual(resetMarker.topics, [])
  facts.reset = { mode: 'minimal', topics: resetMarker.topics }

  const foreign = path.join(root, 'foreign')
  fs.mkdirSync(foreign, { recursive: true })
  fs.writeFileSync(path.join(foreign, 'keep.txt'), 'keep\n', 'utf8')
  const foreignReset = await runGenerator(ctx, ['generate', '--out', foreign, '--reset', '--preset', 'minimal'], { allowFailure: true })
  assert.equal(foreignReset.code, 2)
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
  assert.equal(fs.existsSync(insideRepo), false)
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
  const cli = createRdCli({ cf: path.join(ctx.tempDir, 'bin', `eucli-rd${EXE}`), configPath: clientConfig, cwd: repoRoot })
  await cli.configure(`http://127.0.0.1:${ctx.apiPort}`, profile.key)

  const spaces = await cli.json(['space', 'list'])
  assert.equal(spaces.length, 2, 'showcase 数据集应登记 1 个 dev-space 与 1 个普通 Git 仓库')
  assert.ok(spaces.some(s => s.id === serverState.spaceId && s.kind === 'dev-space'))
  assert.ok(spaces.some(s => s.id === serverState.repoSpaceId && s.kind === 'repo'))

  const status = await cli.json(['status', '--space', serverState.spaceId])
  assert.equal(status.id, serverState.spaceId)
  assert.equal(status.kind, 'dev-space')
  assert.equal(status.mainBranch, 'main')
  assert.deepEqual(status.problems, [])
  for (const branch of serverState.branches) {
    const actual = status.targets.find(item => item.name === branch.name)
    assert.ok(actual && actual.checkedOut, `status 缺少工作树分支 ${branch.name}`)
  }
  assert.ok(
    status.targets.some(item => item.name === serverState.uncheckedOutBranch && !item.checkedOut),
    'status 应包含未检出本地分支',
  )

  return { marker, status }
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
      label: '控制台外壳挂载',
    })
    await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent?.includes("仓库与开发空间")', {
      timeoutMs: 30_000,
      label: '总览页标题',
    })
    const spaceName = serverState.spaceRoot.split('/').pop()
    await page.waitForFunction(
      `document.querySelectorAll('.cc-card').length === 2`,
      { timeoutMs: 30_000, label: '总览页出现两张登记卡片' },
    )

    await page.clickByText('.cc-card', spaceName)
    await page.waitForFunction(
      'document.querySelectorAll(".cc-tabs__tab").length === 3',
      { timeoutMs: 30_000, label: '空间页签加载完成' },
    )
    await page.clickByText('.cc-tabs__tab', '分支')
    await page.waitForFunction(
      `Boolean(document.querySelector('.cc-table'))`,
      { timeoutMs: 30_000, label: '分支表加载完成' },
    )

    const branchTable = await page.textContent('.cc-table')
    for (const branch of serverState.branches) assert.ok(branchTable.includes(branch.name), `分支表缺少 ${branch.name}`)
    assert.ok(branchTable.includes(serverState.uncheckedOutBranch), '分支表应列出未检出分支')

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

    const leaseBin = path.join(ctx.tempDir, 'bin').toLowerCase()
    const gitviewPids = processTree(state.serverPid).filter(entry =>
      /eucli-rdd-gitview/.test(entry.path || entry.name || ''),
    )
    assert.ok(gitviewPids.length >= 1, 'Git 标签应触发 GitView 子进程')
    assert.equal(
      gitviewPids.every(entry => entry.path.toLowerCase().startsWith(leaseBin)),
      true,
      'GitView 必须来自租约内的隔离副本',
    )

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
    cfd: path.join(ctx.tempDir, 'bin', `eucli-rdd${EXE}`),
    serverData: relocated.serverData,
    logsDir: ctx.logsDir,
    repoRoot,
    logName: 'fault-space-cfd.log',
  })
  const negative = { rejections: [] }
  try {
    await waitForServer({ apiPort: ctx.faultsPort, key: profile.key, logPath })
    const cli = createRdCli({
      cf: path.join(ctx.tempDir, 'bin', `eucli-rd${EXE}`),
      configPath: path.join(ctx.tempDir, 'fault-space-client.toml'),
      cwd: repoRoot,
    })
    await cli.configure(`http://127.0.0.1:${ctx.faultsPort}`, profile.key)

    const spaces = await cli.json(['space', 'list'])
    assert.equal(spaces.length, faultManifest.spaces.length, '损坏样本必须整体可装载')

    for (const role of ['not-a-repo', 'broken-head']) {
      const sample = faultManifest.spaces.find(space => space.role === role)
      const res = await cli.run(['status', '--space', sample.spaceId], { allowFailure: true })
      assert.notEqual(res.code, 0, `损坏样本 ${role} 必须被拒绝`)
      assert.ok(combined(res).includes(sample.expect), `损坏样本 ${role} 错误应包含「${sample.expect}」`)
      negative.rejections.push({ role, code: res.code })
    }

    const healthy = faultManifest.spaces.find(space => space.role === 'healthy')
    const status = await cli.json(['status', '--space', healthy.spaceId])
    assert.equal(status.kind, 'dev-space')
    assert.deepEqual(status.problems, [])
    for (const branch of healthy.branches) {
      assert.ok(status.targets.some(target => target.name === branch), `健康空间缺少分支 ${branch}`)
    }
    negative.healthy = { targets: status.targets.length }
  } finally {
    terminateProcessTree(server.pid)
    await waitForPortClosed(ctx.faultsPort, { timeoutMs: 15_000, label: '损坏样本 API 端口' })
    if (fs.existsSync(logPath)) reporter.fact('faultSpaceLog', tailFile(logPath, 5))
  }

  const after = compareFaultHashes(path.join(faultsRoot, 'faults'), samples.files)
  assert.equal(after.ok, true, `故障样本被验证过程篡改：${JSON.stringify(after)}`)
  negative.sha256 = { files: after.count, ok: after.ok }

  const profile2 = readServiceProfile(state.serverData).profile
  const cli2 = createRdCli({
    cf: path.join(ctx.tempDir, 'bin', `eucli-rd${EXE}`),
    configPath: path.join(ctx.tempDir, 'showcase-recheck.toml'),
    cwd: repoRoot,
  })
  await cli2.configure(`http://127.0.0.1:${ctx.apiPort}`, profile2.key)
  const status = await cli2.json(['status', '--space', state.spaceId])
  assert.equal(status.problems.length, 0)
  negative.showcaseIntact = { spaceId: state.spaceId, targets: status.targets.length }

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
        targets: fixture.status.targets.length,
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
        targets: fixture.status.targets.length,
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
