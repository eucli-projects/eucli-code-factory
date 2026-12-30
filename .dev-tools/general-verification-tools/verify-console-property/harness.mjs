#!/usr/bin/env node
// verify-console-property 的托管脚本：在 verify-console-light 已经铺好的隔离栈上，
// 用固定种子做确定性随机状态机交互探索，逐步断言主容器非空、页面不泄露明文 Key、
// 全程 0 console error / 0 pageerror，并把报告写进租约证据目录。
import assert from 'node:assert/strict'
import path from 'node:path'
import process from 'node:process'

import { attachPageTarget, launchHeadlessBrowser } from '../lib/cdp.mjs'
import { readServiceProfile } from '../lib/rdd-stack.mjs'
import { sleep, waitForPortClosed } from '../lib/process-probe.mjs'
import {
  assertRepoRoot,
  readJsonIfExists,
  Reporter,
  repoRootFrom,
  setExitCodeFrom,
  writeJsonEvidence,
} from '../lib/runtime.mjs'

assertRepoRoot(repoRootFrom(import.meta.url))
const REPORT_NAME = 'console-property-report.json'

const requiredEnv = name => {
  const value = String(process.env[name] || '').trim()
  if (!value) throw new Error(`缺少环境变量 ${name}：必须由 eucli-inst 租约注入`)
  return value
}

function leaseContext() {
  const tempDir = requiredEnv('EUCLI_INST_TEMP_DIR')
  return {
    webPort: Number(requiredEnv('EUCLI_INST_PORT_WEB')),
    tempDir,
    logsDir: requiredEnv('EUCLI_INST_LOGS_DIR'),
    evidenceDir: process.env.EUCLI_INST_EVIDENCE_DIR || '',
    stateFile: path.join(tempDir, 'stack-state.json'),
  }
}

function parseOptions(argv) {
  let seed = 20261212
  let steps = 25
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '-h' || arg === '--help') return { help: true, seed, steps }
    if (arg === '--seed' || arg.startsWith('--seed=')) {
      const value = arg === '--seed' ? argv[++i] : arg.slice('--seed='.length)
      if (value === undefined || !/^\d+$/.test(value)) throw new Error('--seed 需要非负整数')
      seed = Number(value)
    } else if (arg === '--steps' || arg.startsWith('--steps=')) {
      const value = arg === '--steps' ? argv[++i] : arg.slice('--steps='.length)
      if (value === undefined || !/^\d+$/.test(value)) throw new Error('--steps 需要正整数')
      steps = Number(value)
    } else {
      throw new Error(`未知参数：${arg}`)
    }
  }
  if (!Number.isInteger(seed) || seed < 0 || seed > 0xffffffff) throw new Error('--seed 应在 0～4294967295 之间')
  if (!Number.isInteger(steps) || steps < 1 || steps > 500) throw new Error('--steps 应在 1～500 之间')
  return { help: false, seed, steps }
}

function createRandom(seed) {
  let state = seed >>> 0
  return () => {
    state = (state + 0x6d2b79f5) >>> 0
    let t = state
    t = Math.imul(t ^ (t >>> 15), t | 1)
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const COVERAGE = [
  { id: 'page.overview', page: 'overview' },
  { id: 'dialog.open', page: 'overview' },
  { id: 'dialog.close', page: 'overview' },
  { id: 'page.space', page: 'space' },
  { id: 'space.branches', page: 'space' },
  { id: 'space.git', page: 'space' },
  { id: 'space.files', page: 'space' },
  { id: 'git.branch', page: 'space' },
  { id: 'git.changes', page: 'space' },
  { id: 'git.history', page: 'space' },
  { id: 'git.commit', page: 'space' },
  { id: 'git.file', page: 'space' },
  { id: 'page.connection', page: 'connection' },
  { id: 'connection.masked', page: 'connection' },
]

function readStateExpression(maskedKey) {
  return `(() => {
    const text = selector => document.querySelector(selector)?.textContent?.trim() ?? '';
    const segmented = label => document.querySelectorAll('.cc-segmented[aria-label="' + label + '"] .cc-segmented__item').length;
    const tabs = Array.from(document.querySelectorAll('.cc-tabs__tab')).map(node => node.textContent.trim());
    return {
      shell: Boolean(document.querySelector('.cc-shell')),
      content: text('.cc-content'),
      dialog: Boolean(document.querySelector('.cc-dialog-overlay')),
      title: text('.cc-page__title'),
      hasCard: Boolean(document.querySelector('.cc-card__body')),
      registerButton: Array.from(document.querySelectorAll('.cc-content button')).some(node => node.textContent.includes('登记仓库')),
      tabs,
      activeTab: text('.cc-tabs__tab--active'),
      gitSelect: Boolean(document.querySelector('.cc-git__picker select')),
      gitMode: segmented('查看内容') > 0,
      gitHasChangesOption: Array.from(document.querySelectorAll('.cc-segmented[aria-label="查看内容"] .cc-segmented__item')).some(node => node.textContent.includes('未提交改动')),
      gitHistoryItems: document.querySelectorAll('.cc-git-history__item').length,
      gitFiles: document.querySelectorAll('.cc-git-history__file').length,
      maskedShown: text('.cc-panel__facts').includes(${JSON.stringify(maskedKey)}),
    };
  })()`
}

const ACTIONS = [
  {
    id: 'nav-overview',
    coverage: 'page.overview',
    page: 'overview',
    available: () => true,
    run: async page => {
      await page.clickSelector('.cc-topbar__brand')
      await waitFor(page, `document.querySelector('.cc-page__title')?.textContent?.trim() === '仓库与目录'`, '总览页')
    },
  },
  {
    id: 'nav-connection',
    coverage: 'page.connection',
    page: 'connection',
    available: () => true,
    run: async page => {
      const onSettings = await page.evaluate(
        `document.querySelector('.cc-page__title')?.textContent?.trim() === '连接设置'`,
      )
      if (!onSettings) await page.clickSelector('.cc-topbar__settings-btn')
      await waitFor(page, `document.querySelector('.cc-page__title')?.textContent?.trim() === '连接设置'`, '连接设置页')
    },
  },
  {
    id: 'dialog-open',
    coverage: 'dialog.open',
    page: 'overview',
    available: state => !state.dialog && state.title === '仓库与目录' && state.registerButton,
    run: async page => {
      await page.clickByText('.cc-content button', '登记仓库')
      await waitFor(page, `Boolean(document.querySelector('.cc-dialog-overlay .cc-dialog'))`, '登记仓库弹窗')
    },
  },
  {
    id: 'dialog-close',
    coverage: 'dialog.close',
    page: 'overview',
    available: state => state.dialog,
    run: async page => {
      await page.evaluate(`(() => { document.querySelector('.cc-dialog-overlay')?.click(); return true; })()`)
      await waitFor(page, `!document.querySelector('.cc-dialog-overlay')`, '弹窗关闭')
    },
  },
  {
    id: 'open-space',
    coverage: 'page.space',
    page: 'space',
    available: state => state.hasCard && state.tabs.length === 0,
    run: async (page, context) => {
      await page.clickByText('.cc-card', context.spaceName)
      await waitFor(page, `document.querySelectorAll('.cc-tabs__tab').length === 3`, '仓库详情页')
    },
  },
  {
    id: 'tab-branches',
    coverage: 'space.branches',
    page: 'space',
    available: state => state.tabs.length === 3,
    run: async page => {
      await page.clickByText('.cc-tabs__tab', '分支')
      await waitFor(page, `document.querySelector('.cc-tabs__tab--active')?.textContent?.includes('分支')`, '分支页签')
    },
  },
  {
    id: 'tab-git',
    coverage: 'space.git',
    page: 'space',
    available: state => state.tabs.length === 3,
    run: async page => {
      await page.clickByText('.cc-tabs__tab', 'Git')
      await waitFor(page, `document.querySelector('.cc-tabs__tab--active')?.textContent?.includes('Git')`, 'Git 页签')
      await waitFor(page, `Boolean(document.querySelector('.cc-git-tab'))`, 'Git 视图数据')
    },
  },
  {
    id: 'tab-files',
    coverage: 'space.files',
    page: 'space',
    available: state => state.tabs.length === 3,
    run: async page => {
      await page.clickByText('.cc-tabs__tab', '文件')
      await waitFor(page, `document.querySelector('.cc-tabs__tab--active')?.textContent?.includes('文件')`, '文件页签')
      await waitFor(page, `Boolean(document.querySelector('.cc-files-tab'))`, '文件视图数据')
    },
  },
  {
    id: 'git-branch',
    coverage: 'git.branch',
    page: 'space',
    available: state => state.activeTab.includes('Git') && state.gitSelect && !state.dialog,
    run: async (page, context) => {
      const hasRepoPicker = await page.evaluate(`Boolean(document.querySelector('select[aria-label="选择子仓库"]'))`)
      if (hasRepoPicker && context.primaryRepoId) {
        await page.setSelectValue('select[aria-label="选择子仓库"]', context.primaryRepoId)
        await waitFor(
          page,
          `[...document.querySelectorAll('.cc-git__picker select:not([aria-label="选择子仓库"]) option')].some(o => o.value === ${JSON.stringify(context.branch)})`,
          `子仓库 ${context.primaryRepoId} 分支列表就绪`,
        )
      }
      await page.setSelectValue('.cc-git__picker select:not([aria-label="选择子仓库"])', context.branch)
      await waitFor(
        page,
        `document.querySelector('.cc-git__picker select:not([aria-label="选择子仓库"])')?.value === ${JSON.stringify(context.branch)}`,
        `Git 目标切换为 ${context.branch}`,
      )
    },
  },
  {
    id: 'git-changes',
    coverage: 'git.changes',
    page: 'space',
    available: state => state.activeTab.includes('Git') && state.gitHasChangesOption,
    run: async page => {
      await page.clickByText('.cc-segmented[aria-label="查看内容"] .cc-segmented__item', '未提交改动')
      await waitFor(page, `Boolean(document.querySelector('.cc-git-changes__title, .cc-empty'))`, '未提交改动视图')
    },
  },
  {
    id: 'git-history',
    coverage: 'git.history',
    page: 'space',
    available: state => state.activeTab.includes('Git') && state.gitMode,
    run: async page => {
      await page.clickByText('.cc-segmented[aria-label="查看内容"] .cc-segmented__item', '提交历史')
      await waitFor(
        page,
        `Boolean(document.querySelector('.cc-git-history__list')) || document.querySelector('.cc-git__side')?.textContent?.includes('还没有提交')`,
        '提交历史视图',
      )
    },
  },
  {
    id: 'git-commit',
    coverage: 'git.commit',
    page: 'space',
    available: state => state.activeTab.includes('Git') && state.gitHistoryItems > 0 && !state.dialog,
    run: async page => {
      await page.clickSelector('.cc-git-history__item')
      await waitFor(
        page,
        `Boolean(document.querySelector('.cc-git-history__files, .cc-git-history__files-error'))`,
        '提交展开后的文件清单',
      )
    },
  },
  {
    id: 'git-file',
    coverage: 'git.file',
    page: 'space',
    available: state => state.activeTab.includes('Git') && state.gitFiles > 0 && !state.dialog,
    run: async page => {
      await page.clickSelector('.cc-git-history__file')
      await waitFor(page, `Boolean(document.querySelector('.cc-git-commit-detail, .cc-git-diff, .cc-git-codeview'))`, '文件详情')
    },
  },
  {
    id: 'connection-masked',
    coverage: 'connection.masked',
    page: 'connection',
    available: state => state.title === '连接设置',
    run: async (page, context) => {
      await waitFor(
        page,
        `document.querySelector('.cc-panel__facts')?.textContent?.includes(${JSON.stringify(context.maskedKey)})`,
        '打码 Key 展示',
      )
    },
  },
]

async function waitFor(page, expression, label, timeoutMs = 30_000) {
  await page.waitForFunction(expression, { timeoutMs, label })
}

async function readState(page, maskedKey) {
  return page.evaluate(readStateExpression(maskedKey))
}

function currentPage(state) {
  if (state.tabs.length === 3) return 'space'
  if (state.title === '连接设置') return 'connection'
  return 'overview'
}

const PREREQUISITES = {
  'space.branches': ['tab-branches'],
  'space.git': ['tab-git'],
  'space.files': ['tab-files'],
  'git.branch': ['tab-git'],
  'git.changes': ['tab-git', 'git-branch'],
  'git.history': ['tab-git'],
  'git.commit': ['tab-git', 'git-history'],
  'git.file': ['tab-git', 'git-history', 'git-commit'],
  'dialog.open': ['nav-overview'],
  'connection.masked': ['nav-connection'],
}

function chooseAction(state, visited, random) {
  if (state.dialog) return ACTIONS.find(action => action.id === 'dialog-close')
  const available = ACTIONS.filter(action => action.available(state))
  assert.ok(available.length > 0, '当前页面没有任何可执行动作')
  const unvisited = available.filter(action => !visited.has(action.coverage))
  if (unvisited.length > 0) return unvisited[Math.floor(random() * unvisited.length)]
  const pending = COVERAGE.find(item => !visited.has(item.id))
  if (pending) {
    for (const id of PREREQUISITES[pending.id] || []) {
      const prerequisite = ACTIONS.find(action => action.id === id)
      if (prerequisite?.available(state)) return prerequisite
    }
    if (pending.page !== currentPage(state)) {
      if (pending.page === 'space') {
        const open = ACTIONS.find(action => action.id === 'open-space')
        if (currentPage(state) === 'overview' && open.available(state)) return open
        return ACTIONS.find(action => action.id === 'nav-overview')
      }
      const nav = ACTIONS.find(action => action.id === `nav-${pending.page}`)
      if (nav) return nav
    }
  }
  return available[Math.floor(random() * available.length)]
}

async function inspectPage(page, key) {
  const snapshot = await page.evaluate(`(() => {
    const text = document.body?.innerText ?? '';
    const values = Array.from(document.querySelectorAll('input, textarea')).map(node => node.value ?? '').join('\\n');
    return {
      shell: Boolean(document.querySelector('.cc-shell')),
      content: (document.querySelector('.cc-content')?.textContent ?? '').trim(),
      text,
      values,
    };
  })()`)
  assert.equal(snapshot.shell, true, '主容器 .cc-shell 必须存在')
  assert.ok(snapshot.content.length > 0, '主内容区不得为空')
  const leaked = (snapshot.text + '\n' + snapshot.values).includes(key)
  assert.equal(leaked, false, '页面文本与输入框不得出现隔离 eucli-rdd 的明文 Key')
  assert.equal(page.diagnostics.consoleErrors.length, 0, `console error：${JSON.stringify(page.diagnostics.consoleErrors)}`)
  assert.equal(page.diagnostics.pageErrors.length, 0, `未捕获异常：${JSON.stringify(page.diagnostics.pageErrors)}`)
  assert.equal(page.diagnostics.logErrors.length, 0, `error 级日志：${JSON.stringify(page.diagnostics.logErrors)}`)
}

async function verify() {
  const options = parseOptions(process.argv.slice(3))
  if (options.help) {
    process.stdout.write('用法：harness.mjs verify [--seed 20261212] [--steps 25]\n')
    return
  }
  const ctx = leaseContext()
  const stack = readJsonIfExists(ctx.stateFile)
  if (!stack) throw new Error(`缺少托管状态文件：${ctx.stateFile}`)
  const { profile } = readServiceProfile(path.join(requiredEnv('EUCLI_INST_DATA_DIR'), 'server'))
  const maskedKey = `${profile.key.slice(0, 4)}${'*'.repeat(8)}`
  const context = { maskedKey, branch: stack.branch, spaceName: stack.spaceName }
  const baseUrl = `http://127.0.0.1:${ctx.webPort}`
  const random = createRandom(options.seed)
  const visited = new Set()
  const trace = []
  const startedAt = Date.now()
  const reporter = new Reporter('verify-console-property', { evidenceDir: ctx.evidenceDir })
  let browser
  let page
  let finished = false

  try {
    browser = await launchHeadlessBrowser({
      userDataDir: path.join(ctx.tempDir, 'property-browser-profile'),
      logPath: path.join(ctx.logsDir, 'property-browser.log'),
    })
    page = await attachPageTarget({ port: browser.port })
    await page.navigate(`${baseUrl}/`, { timeoutMs: 45_000 })
    await waitFor(page, 'Boolean(document.querySelector(".cc-shell"))', '控制台外壳挂载', 45_000)
    await waitFor(page, `Boolean(document.querySelector('.cc-card__body'))`, '总览页卡片', 45_000)

    for (let index = 0; index < options.steps; index += 1) {
      const current = await readState(page, maskedKey)
      const action = chooseAction(current, visited, random)
      await reporter.step(`${index + 1}/${options.steps} ${action.id}`, async () => {
        const stepStarted = Date.now()
        await action.run(page, context)
        await sleep(100)
        await inspectPage(page, profile.key)
        visited.add(action.coverage)
        trace.push({
          step: index + 1,
          action: action.id,
          coverage: action.coverage,
          durationMs: Date.now() - stepStarted,
        })
      })
    }

    const missing = COVERAGE.filter(item => !visited.has(item.id)).map(item => item.id)
    assert.deepEqual(missing, [], `随机探索没有覆盖全部状态：${missing.join('、')}`)
    await sleep(300)
    await inspectPage(page, profile.key)
    const report = {
      atom: 'verify-console-property',
      ok: true,
      seed: options.seed,
      steps: options.steps,
      startedAt: new Date(startedAt).toISOString(),
      finishedAt: new Date().toISOString(),
      durationMs: Date.now() - startedAt,
      coverage: { required: COVERAGE.map(item => item.id), visited: [...visited] },
      actions: trace,
      diagnostics: page.diagnostics.summary(),
      plaintextLeaks: 0,
      stack: { spaceId: stack.spaceId, branch: stack.branch },
    }
    writeJsonEvidence(ctx.evidenceDir, REPORT_NAME, report)
    reporter.finish({ seed: options.seed, steps: options.steps })
    finished = true
    process.stdout.write(
      `\n[verify-console-property] ALL PASS（种子 ${options.seed}，${options.steps} 步，覆盖 ${visited.size}/${COVERAGE.length}，0 错，0 明文 Key 泄露）\n`,
    )
  } catch (error) {
    writeJsonEvidence(ctx.evidenceDir, REPORT_NAME, {
      atom: 'verify-console-property',
      ok: false,
      seed: options.seed,
      steps: options.steps,
      startedAt: new Date(startedAt).toISOString(),
      finishedAt: new Date().toISOString(),
      durationMs: Date.now() - startedAt,
      error: String(error?.message || error),
      coverage: { required: COVERAGE.map(item => item.id), visited: [...visited] },
      actions: trace,
      diagnostics: page ? page.diagnostics.summary() : undefined,
    })
    reporter.fail(error)
    throw error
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
  }
}

const mode = process.argv[2]
if (mode === 'verify') {
  verify().catch(error => {
    setExitCodeFrom(error)
  })
} else {
  process.stderr.write('用法：harness.mjs verify [--seed 20261212] [--steps 25]\n')
  process.exit(2)
}
