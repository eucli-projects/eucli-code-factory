#!/usr/bin/env node
// verify-console-property 的托管脚本：在 verify-console-light 已经铺好的隔离栈上，
// 用固定种子做确定性随机状态机交互探索，逐步断言主容器非空、页面不泄露明文 Key、
// 全程 0 console error / 0 pageerror，并把报告写进租约证据目录。
import assert from 'node:assert/strict'
import path from 'node:path'
import process from 'node:process'

import { attachPageTarget, launchHeadlessBrowser } from '../lib/cdp.mjs'
import { readServiceProfile } from '../lib/cfd-stack.mjs'
import { sleep, waitForPortClosed } from '../lib/process-probe.mjs'
import {
  assertRepoRoot,
  readJsonIfExists,
  Reporter,
  repoRootFrom,
  setExitCodeFrom,
  writeJsonEvidence,
} from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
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
  let steps = 30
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

// 确定性 PRNG（mulberry32）：同一种子在任意机器上都产出同一串随机数。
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

// 覆盖目标：状态机优先选择尚未覆盖的动作，覆盖齐了再纯随机游走。
const COVERAGE = [
  { id: 'page.overview', page: 'overview' },
  { id: 'page.space', page: 'space' },
  { id: 'space.branches', page: 'space' },
  { id: 'dialog.open', page: 'space' },
  { id: 'dialog.close', page: 'space' },
  { id: 'space.prs', page: 'space' },
  { id: 'prs.filter', page: 'space' },
  { id: 'prs.expand', page: 'space' },
  { id: 'space.git', page: 'space' },
  { id: 'git.branch', page: 'space' },
  { id: 'git.changes', page: 'space' },
  { id: 'git.history', page: 'space' },
  { id: 'git.commit', page: 'space' },
  { id: 'git.file', page: 'space' },
  { id: 'space.tasks', page: 'space' },
  { id: 'page.feedback', page: 'feedback' },
  { id: 'feedback.filter', page: 'feedback' },
  { id: 'feedback.kind', page: 'feedback' },
  { id: 'feedback.dialog', page: 'feedback' },
  { id: 'page.guides', page: 'guides' },
  { id: 'guides.item', page: 'guides' },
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
      tabs,
      activeTab: text('.cc-tabs__tab--active'),
      openBranchButton: Array.from(document.querySelectorAll('.cc-content button')).some(node => node.textContent.includes('开分支')),
      prFilter: segmented('PR 状态') > 0,
      prToggle: Boolean(document.querySelector('.cc-pr-card__toggle')),
      gitSelect: Boolean(document.querySelector('.cc-git__picker select')),
      gitMode: segmented('查看内容') > 0,
      gitHistoryItems: document.querySelectorAll('.cc-git-history__item').length,
      gitFiles: document.querySelectorAll('.cc-git-history__file').length,
      feedbackSegmented: segmented('反馈状态') > 0,
      feedbackKind: Boolean(document.querySelector('#cc-feedback-kind')),
      feedbackActions: document.querySelectorAll('.cc-feedback .cc-form__actions button').length,
      guideItems: document.querySelectorAll('.cc-guides__nav button').length,
      connectionInput: Boolean(document.querySelector('#cc-connection-key')),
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
      await page.clickByText('.cc-sidebar__item', '总览')
      await waitFor(page, `document.querySelector('.cc-page__title')?.textContent?.trim() === '开发空间'`, '总览页')
    },
  },
  {
    id: 'nav-feedback',
    coverage: 'page.feedback',
    page: 'feedback',
    available: () => true,
    run: async page => {
      await page.clickByText('.cc-sidebar__item', '体系反馈')
      await waitFor(page, `document.querySelector('.cc-page__title')?.textContent?.trim() === '体系反馈'`, '体系反馈页')
    },
  },
  {
    id: 'nav-guides',
    coverage: 'page.guides',
    page: 'guides',
    available: () => true,
    run: async page => {
      await page.clickByText('.cc-sidebar__item', '指南')
      await waitFor(page, `document.querySelector('.cc-page__title')?.textContent?.trim() === '指南'`, '指南页')
    },
  },
  {
    id: 'nav-connection',
    coverage: 'page.connection',
    page: 'connection',
    available: () => true,
    run: async page => {
      await page.clickByText('.cc-sidebar__item', '连接设置')
      await waitFor(page, `document.querySelector('.cc-page__title')?.textContent?.trim() === '连接设置'`, '连接设置页')
    },
  },
  {
    id: 'open-space',
    coverage: 'page.space',
    page: 'space',
    available: state => state.hasCard && state.tabs.length === 0,
    run: async page => {
      await page.clickSelector('.cc-card__body')
      await waitFor(page, `document.querySelectorAll('.cc-tabs__tab').length >= 4`, '开发空间详情页')
    },
  },
  {
    id: 'tab-branches',
    coverage: 'space.branches',
    page: 'space',
    available: state => state.tabs.length >= 4,
    run: async page => {
      await page.clickByText('.cc-tabs__tab', '分支')
      await waitFor(page, `document.querySelector('.cc-tabs__tab--active')?.textContent?.includes('分支')`, '分支标签页')
    },
  },
  {
    id: 'tab-prs',
    coverage: 'space.prs',
    page: 'space',
    available: state => state.tabs.length >= 4,
    run: async page => {
      await page.clickByText('.cc-tabs__tab', 'PR')
      await waitFor(page, `document.querySelector('.cc-tabs__tab--active')?.textContent?.includes('PR')`, 'PR 标签页')
    },
  },
  {
    id: 'tab-git',
    coverage: 'space.git',
    page: 'space',
    available: state => state.tabs.length >= 4,
    run: async page => {
      await page.clickByText('.cc-tabs__tab', 'Git')
      await waitFor(page, `document.querySelector('.cc-tabs__tab--active')?.textContent?.includes('Git')`, 'Git 标签页')
      await waitFor(page, `Boolean(document.querySelector('.cc-git-tab'))`, 'Git 视图数据')
    },
  },
  {
    id: 'tab-tasks',
    coverage: 'space.tasks',
    page: 'space',
    available: state => state.tabs.length >= 4,
    run: async page => {
      await page.clickByText('.cc-tabs__tab', '任务')
      await waitFor(page, `document.querySelector('.cc-tabs__tab--active')?.textContent?.includes('任务')`, '任务标签页')
    },
  },
  {
    id: 'dialog-open',
    coverage: 'dialog.open',
    page: 'space',
    available: state => !state.dialog && state.activeTab.includes('分支') && state.openBranchButton,
    run: async page => {
      await page.clickByText('.cc-content button', '开分支')
      await waitFor(page, `Boolean(document.querySelector('.cc-dialog-overlay .cc-dialog'))`, '开分支弹窗')
    },
  },
  {
    id: 'dialog-close',
    coverage: 'dialog.close',
    page: 'space',
    available: state => state.dialog,
    run: async page => {
      await page.evaluate(`(() => { document.querySelector('.cc-dialog-overlay')?.click(); return true; })()`)
      await waitFor(page, `!document.querySelector('.cc-dialog-overlay')`, '弹窗关闭')
    },
  },
  {
    id: 'prs-filter-all',
    coverage: 'prs.filter',
    page: 'space',
    available: state => state.activeTab.includes('PR') && state.prFilter,
    run: async page => {
      await page.clickByText('.cc-segmented[aria-label="PR 状态"] .cc-segmented__item', '全部')
      await waitFor(
        page,
        `document.querySelector('.cc-segmented[aria-label="PR 状态"] .cc-segmented__item[aria-pressed="true"]')?.textContent?.includes('全部')`,
        'PR 筛选：全部',
      )
    },
  },
  {
    id: 'prs-expand',
    coverage: 'prs.expand',
    page: 'space',
    available: state => state.activeTab.includes('PR') && state.prToggle,
    run: async page => {
      await page.clickSelector('.cc-pr-card__toggle')
      await sleep(120)
    },
  },
  {
    id: 'git-branch',
    coverage: 'git.branch',
    page: 'space',
    available: state => state.activeTab.includes('Git') && state.gitSelect && !state.dialog,
    run: async (page, context) => {
      await page.setSelectValue('.cc-git__picker select', context.branch)
      await waitFor(
        page,
        `document.querySelector('.cc-git__picker select')?.value === ${JSON.stringify(context.branch)}`,
        `Git 目标切换为 ${context.branch}`,
      )
    },
  },
  {
    id: 'git-changes',
    coverage: 'git.changes',
    page: 'space',
    available: state => state.activeTab.includes('Git') && state.gitMode,
    run: async page => {
      await page.clickByText('.cc-segmented[aria-label="查看内容"] .cc-segmented__item', '未提交改动')
      await waitFor(page, `Boolean(document.querySelector('.cc-git-changes__title'))`, '未提交改动视图')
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
      await waitFor(page, `Boolean(document.querySelector('.cc-git-commit-detail'))`, '提交文件详情')
    },
  },
  {
    id: 'feedback-filter-all',
    coverage: 'feedback.filter',
    page: 'feedback',
    available: state => state.title === '体系反馈' && state.feedbackSegmented,
    run: async page => {
      await page.clickByText('.cc-segmented[aria-label="反馈状态"] .cc-segmented__item', '全部')
      await waitFor(
        page,
        `document.querySelector('.cc-segmented[aria-label="反馈状态"] .cc-segmented__item[aria-pressed="true"]')?.textContent?.includes('全部')`,
        '反馈筛选：全部',
      )
    },
  },
  {
    id: 'feedback-kind',
    coverage: 'feedback.kind',
    page: 'feedback',
    available: state => state.title === '体系反馈' && state.feedbackKind,
    run: async page => {
      await page.setSelectValue('#cc-feedback-kind', 'bug')
      await waitFor(page, `document.querySelector('#cc-feedback-kind')?.value === 'bug'`, '反馈类型筛选：缺陷')
    },
  },
  {
    id: 'feedback-dialog',
    coverage: 'feedback.dialog',
    page: 'feedback',
    available: state => state.title === '体系反馈' && state.feedbackActions > 0 && !state.dialog,
    run: async page => {
      await page.evaluate(`(() => {
        const button = document.querySelector('.cc-feedback .cc-form__actions button');
        if (!button) return false;
        button.click();
        return true;
      })()`)
      await waitFor(page, `Boolean(document.querySelector('.cc-dialog-overlay .cc-dialog'))`, '反馈处理弹窗')
      await page.evaluate(`(() => { document.querySelector('.cc-dialog-overlay')?.click(); return true; })()`)
      await waitFor(page, `!document.querySelector('.cc-dialog-overlay')`, '反馈弹窗关闭')
    },
  },
  {
    id: 'guides-item',
    coverage: 'guides.item',
    page: 'guides',
    available: state => state.title === '指南' && state.guideItems >= 2,
    run: async page => {
      await page.evaluate(`(() => {
        const buttons = Array.from(document.querySelectorAll('.cc-guides__nav button'));
        if (buttons.length < 2) return false;
        buttons[1].click();
        return true;
      })()`)
      await waitFor(
        page,
        `(document.querySelector('.cc-markdown')?.textContent ?? '').length > 100`,
        '指南正文',
      )
    },
  },
  {
    id: 'connection-masked',
    coverage: 'connection.masked',
    page: 'connection',
    available: state => state.title === '连接设置' && state.connectionInput,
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
  if (state.tabs.length >= 4) return 'space'
  if (state.title === '体系反馈') return 'feedback'
  if (state.title === '指南') return 'guides'
  if (state.title === '连接设置') return 'connection'
  return 'overview'
}

// 未覆盖动作的前置动作：把状态机带回动作所在的页签或页面。
const PREREQUISITES = {
  'space.branches': ['tab-branches'],
  'space.prs': ['tab-prs'],
  'space.git': ['tab-git'],
  'space.tasks': ['tab-tasks'],
  'dialog.open': ['tab-branches'],
  'dialog.close': ['tab-branches'],
  'prs.filter': ['tab-prs'],
  'prs.expand': ['tab-prs'],
  'git.branch': ['tab-git'],
  'git.changes': ['tab-git'],
  'git.history': ['tab-git'],
  'git.commit': ['tab-git'],
  'git.file': ['tab-git'],
  'feedback.filter': ['nav-feedback'],
  'feedback.kind': ['nav-feedback'],
  'feedback.dialog': ['nav-feedback'],
  'guides.item': ['nav-guides'],
  'connection.masked': ['nav-connection'],
}

function chooseAction(state, visited, random) {
  // 弹窗打开时优先关闭，避免遮罩层把所有后续交互都变成“盲点”。
  if (state.dialog) return ACTIONS.find(action => action.id === 'dialog-close')
  const available = ACTIONS.filter(action => action.available(state))
  assert.ok(available.length > 0, '当前页面没有任何可执行动作')
  const unvisited = available.filter(action => !visited.has(action.coverage))
  if (unvisited.length > 0) return unvisited[Math.floor(random() * unvisited.length)]
  const pending = COVERAGE.find(item => !visited.has(item.id))
  if (pending) {
    // 当前页没有未覆盖动作：先走前置页签/页面，再确定性地导航过去，避免随机游走到不了。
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
  assert.equal(leaked, false, '页面文本与输入框不得出现隔离 eucli-cfd 的明文 Key')
  assert.equal(page.diagnostics.consoleErrors.length, 0, `console error：${JSON.stringify(page.diagnostics.consoleErrors)}`)
  assert.equal(page.diagnostics.pageErrors.length, 0, `未捕获异常：${JSON.stringify(page.diagnostics.pageErrors)}`)
  assert.equal(page.diagnostics.logErrors.length, 0, `error 级日志：${JSON.stringify(page.diagnostics.logErrors)}`)
}

async function verify() {
  const options = parseOptions(process.argv.slice(3))
  if (options.help) {
    process.stdout.write('用法：harness.mjs verify [--seed 20261212] [--steps 30]\n')
    return
  }
  const ctx = leaseContext()
  const stack = readJsonIfExists(ctx.stateFile)
  if (!stack) throw new Error(`缺少托管状态文件：${ctx.stateFile}`)
  const { profile } = readServiceProfile(path.join(requiredEnv('EUCLI_INST_DATA_DIR'), 'server'))
  const maskedKey = `${profile.key.slice(0, 4)}${'*'.repeat(8)}`
  const context = { maskedKey, branch: stack.branch }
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
    await waitFor(page, `Boolean(document.querySelector('.cc-card__body'))`, '总览页开发空间卡片', 45_000)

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
      stack: { spaceId: stack.spaceId, branch: stack.branch, prId: stack.prId },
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
  process.stderr.write('用法：harness.mjs verify [--seed 20261212] [--steps 30]\n')
  process.exit(2)
}
