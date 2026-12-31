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
import { verifyBrowsePreferencesStep } from './verify-preferences-step.mjs'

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

  // 1. 构造通用多仓库目录（主项目 gitview + 关联工作树 + 未检出本地分支，以及第二独立子仓库 docs-repo）
  const spaceDir = path.join(spacesParent, 'project-workspace')
  const mainRepo = path.join(spaceDir, 'gitview')
  const secondRepo = path.join(spaceDir, 'docs-repo')
  const branch = 'feat/console-demo'
  const uncheckedBranch = 'archive/ref-only'
  const secondBranch = 'docs-main'
  const worktree = path.join(spaceDir, 'worktrees', 'feat-console-demo')
  fs.mkdirSync(path.join(spaceDir, 'worktrees'), { recursive: true })
  await gitOutput(['clone', '-q', fixtureInfo.repo, mainRepo], { cwd: repoRoot })
  await gitOutput(['-C', mainRepo, 'config', 'core.autocrlf', 'false'], { cwd: repoRoot })
  await gitOutput(['-C', mainRepo, 'worktree', 'add', '-q', '-b', branch, worktree, 'HEAD'], { cwd: repoRoot })
  await gitOutput(['-C', mainRepo, 'branch', uncheckedBranch, 'HEAD'], { cwd: repoRoot })

  fs.mkdirSync(secondRepo, { recursive: true })
  await gitOutput(['init', '-q', '-b', secondBranch], { cwd: secondRepo })
  fs.writeFileSync(path.join(secondRepo, 'guide.md'), '# 独立文档子仓库\n\n用于验证多仓库目录子仓库切换。\n', 'utf8')
  await gitOutput(['-C', secondRepo, 'add', '.'], { cwd: repoRoot })
  await gitOutput(
    ['-C', secondRepo, '-c', 'user.name=验证', '-c', 'user.email=verify@example.com', 'commit', '-q', '-m', '文档仓：初始提交'],
    { cwd: repoRoot },
  )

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

  // 3. 构造普通非 Git 本地文件夹
  const plainFolderDir = path.join(spacesParent, 'plain-notes')
  fs.mkdirSync(path.join(plainFolderDir, 'docs'), { recursive: true })
  fs.writeFileSync(path.join(plainFolderDir, 'docs', 'hello.md'), '# 普通文件夹演示\n\n非 Git 目录同样支持只读文件预览。\n', 'utf8')

  // 4. 构造刚 git init 尚无提交的空仓库（验证不误报红框工作树异常且温和展示）
  const unbornDir = path.join(spacesParent, 'unborn-repo')
  fs.mkdirSync(unbornDir, { recursive: true })
  await gitOutput(['init', '-q', '-b', 'main'], { cwd: unbornDir })
  fs.writeFileSync(path.join(unbornDir, 'draft.txt'), 'unborn draft\n', 'utf8')

  const registration = await cli.json(['space', 'register', spaceDir])
  const ordinaryReg = await cli.json(['space', 'register', ordinaryDir])
  const folderReg = await cli.json(['space', 'register', plainFolderDir])
  const unbornReg = await cli.json(['space', 'register', unbornDir])
  await cli.json([
    'space',
    'icon',
    'set',
    '--space',
    registration.id,
    '--svg',
    '<svg viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="#1f5f4f"/><circle cx="16" cy="16" r="7" fill="#f6f4ef"/></svg>',
  ])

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
    folderId: folderReg.id,
    folderName: path.basename(folderReg.root),
    folderRoot: folderReg.root,
    unbornId: unbornReg.id,
    unbornName: path.basename(unbornReg.root),
    primaryRepoId: 'gitview',
    secondRepoId: 'docs-repo',
    secondBranch,
    branch,
    uncheckedBranch,
    worktree,
    consoleData,
    consoleReadyUrl: consoleStack.ready.url,
    openFolderRecord: consoleStack.openFolderRecord,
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
    await reporter.step('1/6 顶栏居中搜索、双视图拖拽排序与持久化', async () => {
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
      await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent?.includes("仓库与目录")', {
        timeoutMs: 30_000,
        label: '总览页标题',
      })
      await page.waitForFunction(
        `document.querySelectorAll('.cc-card').length === 4`,
        { timeoutMs: 30_000, label: '总览页出现四张登记卡片（多仓库目录、Git 仓库、普通文件夹与 0 提交空仓库）' },
      )
      await page.waitForFunction(
        `Boolean(document.querySelector('.cc-card[data-space-id="${state.spaceId}"] .cc-card__footer')?.textContent?.includes('docs-repo') && document.querySelector('.cc-card[data-space-id="${state.ordinaryId}"] .cc-card__footer')?.textContent?.includes('主分支') && document.querySelector('.cc-card[data-space-id="${state.folderId}"] .cc-card__folder-hint')?.textContent?.includes('普通文件夹') && document.querySelector('.cc-card[data-space-id="${state.unbornId}"] .cc-card__footer')?.textContent?.includes('尚无提交'))`,
        { timeoutMs: 30_000, label: '四张卡片状态全部就绪（多仓库目录列出子仓库预览且 0 提交空仓库显示尚无提交）' },
      )
      const unbornBadCard = await page.evaluate(
        `Boolean(document.querySelector('.cc-card[data-space-id="${state.unbornId}"]')?.classList.contains('cc-card--bad'))`,
      )
      assert.equal(unbornBadCard, false, '刚 git init 尚无提交的仓库卡片不得标红异常')

      // 校验总览页手动刷新按钮存在且可点击。
      await page.clickByText('.cc-overview__actions button', '刷新')

      const overview = await page.textContent('.cc-content')
      assert.ok(overview.includes(state.spaceName), '总览应包含多仓库目录名')
      assert.ok(overview.includes(state.ordinaryName), '总览应包含普通仓库名')
      assert.ok(overview.includes(state.folderName), '总览应包含普通文件夹名')
      assert.ok(overview.includes(state.unbornName), '总览应包含 0 提交空仓库名')
      assert.match(overview, /2 个仓库/)
      assert.match(overview, /Git 仓库/)
      assert.match(overview, /文件夹/)

      // 校验全局左侧侧边栏已取消，且顶栏右侧存在齿轮设置按钮。
      const topbarShellCheck = await page.evaluate(`(() => {
        const bar = document.querySelector('.cc-topbar')?.getBoundingClientRect();
        const gear = document.querySelector('.cc-topbar__right .cc-topbar__settings-btn');
        const gearRect = gear?.getBoundingClientRect();
        return {
          hasGlobalSidebar: Boolean(document.querySelector('.cc-sidebar')),
          hasSpaceSidebarOnOverview: Boolean(document.querySelector('.cc-space-sidebar')),
          hasGearSvg: Boolean(gear?.querySelector('svg')),
          gearOnRightHalf: Boolean(bar && gearRect && gearRect.left > bar.left + bar.width / 2),
        };
      })()`)
      assert.deepEqual(topbarShellCheck, {
        hasGlobalSidebar: false,
        hasSpaceSidebarOnOverview: false,
        hasGearSvg: true,
        gearOnRightHalf: true,
      })

      // 校验顶栏搜索框严格水平居中。
      const centerDelta = await page.evaluate(`(() => {
        const bar = document.querySelector('.cc-topbar')?.getBoundingClientRect();
        const search = document.querySelector('.cc-topbar__search')?.getBoundingClientRect();
        if (!bar || !search) return 9999;
        return Math.abs((bar.left + bar.width / 2) - (search.left + search.width / 2));
      })()`)
      assert.ok(centerDelta <= 4, `顶栏搜索框应居中对齐，实际中心偏差 ${centerDelta}px`)

      // 校验卡片头部释放完整宽度，徽标与菜单落在统计区右侧且展开菜单不被裁切。
      const cardLayout = await page.evaluate(`(() => {
        const card = document.querySelector('.cc-card');
        if (!card) return null;
        return {
          headerHasBadge: Boolean(card.querySelector('.cc-card__header .cc-badge')),
          headerHasMenu: Boolean(card.querySelector('.cc-card__header .cc-menu')),
          statsHasBadge: Boolean(card.querySelector('.cc-card__stats-row .cc-badge')),
          statsHasMenu: Boolean(card.querySelector('.cc-card__stats-row .cc-menu')),
        };
      })()`)
      assert.deepEqual(cardLayout, {
        headerHasBadge: false,
        headerHasMenu: false,
        statsHasBadge: true,
        statsHasMenu: true,
      })
      await page.clickSelector('.cc-card .cc-menu__trigger')
      await page.waitForFunction('Boolean(document.querySelector(".cc-card .cc-menu__list"))', {
        timeoutMs: 10_000,
        label: '卡片统计区菜单正常展开',
      })
      const menuRect = await page.evaluate(`(() => {
        const list = document.querySelector('.cc-card .cc-menu__list')?.getBoundingClientRect();
        return list ? { width: list.width, height: list.height } : null;
      })()`)
      assert.ok(menuRect && menuRect.height >= 24 && menuRect.width >= 80, `展开菜单不应被裁切：${JSON.stringify(menuRect)}`)
      // 关闭菜单以便后续拖拽校验。
      await page.clickSelector('.cc-card .cc-menu__trigger')
      await page.waitForFunction('!document.querySelector(".cc-card .cc-menu__list")', {
        timeoutMs: 10_000,
        label: '卡片菜单收起',
      })

      // 校验自定义 SVG 图标（CLI 写入）与默认占位图标在卡片视图正常渲染且图片不干扰拖拽。
      const cardIconCheck = await page.waitForFunction(
        `(() => {
          const customImg = document.querySelector('.cc-card[data-space-id="${state.spaceId}"] .cc-space-icon--custom .cc-space-icon__img');
          const defaultTile = document.querySelector('.cc-card[data-space-id="${state.ordinaryId}"] .cc-space-icon--default .cc-space-icon__monogram');
          if (!customImg || !defaultTile) return null;
          if (!customImg.complete || customImg.naturalWidth <= 0) return null;
          return {
            src: customImg.getAttribute('src') || '',
            draggable: customImg.draggable,
            monogram: (defaultTile.textContent || '').trim(),
          };
        })()`,
        { timeoutMs: 15_000, label: '卡片视图自定义 SVG 图标加载完成且默认占位图标可见' },
      )
      assert.ok(cardIconCheck.src.startsWith('data:image/svg+xml;charset=utf-8,'), '自定义图标必须经 SVG Data URI 沙箱渲染')
      assert.equal(cardIconCheck.draggable, false, 'SVG 图标 img 必须关闭原生 draggable 以免干扰拖拽排序')
      assert.ok(cardIconCheck.monogram.length >= 1, '未设置图标的仓库应展示默认占位字母印记')

      // 校验桌面端「设置图标」弹窗：非法脚本即时拦截、合法 SVG 实时预览并持久化保存、恢复默认图标。
      await page.clickSelector(`.cc-card[data-space-id="${state.ordinaryId}"] .cc-menu__trigger`)
      await page.clickByText('.cc-menu__item', '设置图标')
      await page.waitForFunction('Boolean(document.querySelector("#cc-space-icon-svg"))', {
        timeoutMs: 10_000,
        label: '打开设置图标弹窗',
      })
      await page.setTextareaValue('#cc-space-icon-svg', '<svg viewBox="0 0 16 16"><script>alert(1)</script></svg>')
      await page.waitForFunction('Boolean(document.querySelector(".cc-icon-dialog__warn"))', {
        timeoutMs: 10_000,
        label: '含 script 的 SVG 弹出即时拦截提示',
      })
      const saveDisabledOnBad = await page.evaluate(
        `Boolean([...document.querySelectorAll('.cc-dialog__footer button')].find(b => b.textContent?.includes('保存图标'))?.disabled)`,
      )
      assert.equal(saveDisabledOnBad, true, '非法 SVG 时保存按钮必须禁用')

      await page.setTextareaValue(
        '#cc-space-icon-svg',
        '<svg viewBox="0 0 32 32"><polygon points="16,4 28,28 4,28" fill="#d08a2c"/></svg>',
      )
      await page.waitForFunction('Boolean(document.querySelector(".cc-icon-dialog__ok"))', {
        timeoutMs: 10_000,
        label: '合法 SVG 预览就绪',
      })
      await page.clickByText('.cc-dialog__footer button', '保存图标')
      await page.waitForFunction('!document.querySelector("#cc-space-icon-svg")', {
        timeoutMs: 15_000,
        label: '保存自定义图标并关闭弹窗',
      })
      await page.waitForFunction(
        `Boolean(document.querySelector('.cc-card[data-space-id="${state.ordinaryId}"] .cc-space-icon--custom .cc-space-icon__img'))`,
        { timeoutMs: 15_000, label: '保存后普通仓库卡片切换为自定义 SVG 图标' },
      )
      await page.navigate(`${baseUrl}/`, { timeoutMs: 45_000 })
      await page.waitForFunction(
        `Boolean(document.querySelector('.cc-card[data-space-id="${state.ordinaryId}"] .cc-space-icon--custom .cc-space-icon__img'))`,
        { timeoutMs: 30_000, label: '刷新后桌面端保存的 SVG 图标保持持久化' },
      )
      await page.clickSelector(`.cc-card[data-space-id="${state.ordinaryId}"] .cc-menu__trigger`)
      await page.clickByText('.cc-menu__item', '设置图标')
      await page.waitForFunction('Boolean(document.querySelector("#cc-space-icon-svg"))', {
        timeoutMs: 10_000,
        label: '再次打开设置图标弹窗准备恢复默认',
      })
      await page.clickByText('.cc-dialog__footer button', '恢复默认图标')
      await page.waitForFunction('!document.querySelector("#cc-space-icon-svg")', {
        timeoutMs: 15_000,
        label: '恢复默认图标并关闭弹窗',
      })
      await page.waitForFunction(
        `Boolean(document.querySelector('.cc-card[data-space-id="${state.ordinaryId}"] .cc-space-icon--default'))`,
        { timeoutMs: 15_000, label: '恢复默认后卡片重新展示占位图标' },
      )

      // 卡片视图真实鼠标拖拽排序：将第 2 张拖到第 1 张位置并核验刷新后持久化。
      const cardOrderExpr = `[...document.querySelectorAll('.cc-card')].map(n => n.getAttribute('data-space-id'))`
      assert.deepEqual(await page.evaluate(cardOrderExpr), [state.spaceId, state.ordinaryId, state.folderId, state.unbornId])
      await page.dragBetween(
        `.cc-card[data-space-id="${state.ordinaryId}"]`,
        `.cc-card[data-space-id="${state.spaceId}"]`,
      )
      await page.waitForFunction(
        `JSON.stringify(${cardOrderExpr}) === ${JSON.stringify(JSON.stringify([state.ordinaryId, state.spaceId, state.folderId, state.unbornId]))}`,
        { timeoutMs: 15_000, label: '卡片拖拽后顺序翻转' },
      )
      await page.navigate(`${baseUrl}/`, { timeoutMs: 45_000 })
      await page.waitForFunction(
        `JSON.stringify(${cardOrderExpr}) === ${JSON.stringify(JSON.stringify([state.ordinaryId, state.spaceId, state.folderId, state.unbornId]))}`,
        { timeoutMs: 30_000, label: '刷新后卡片拖拽顺序保持持久化' },
      )

      // 切换到列表视图：验证行高约 1.4x（>=54px）并用真实鼠标拖拽把顺序拖回并持久化。
      await page.clickByText('.cc-segmented__item', '列表')
      const rowOrderExpr = `[...document.querySelectorAll('.cc-space-row')].map(n => n.getAttribute('data-space-id'))`
      await page.waitForFunction(
        `JSON.stringify(${rowOrderExpr}) === ${JSON.stringify(JSON.stringify([state.ordinaryId, state.spaceId, state.folderId, state.unbornId]))}`,
        { timeoutMs: 15_000, label: '列表视图渲染 4 条条目行' },
      )
      const rowHeight = await page.evaluate(`document.querySelector('.cc-space-row')?.getBoundingClientRect().height ?? 0`)
      assert.ok(rowHeight >= 54, `列表行高应达到约 1.4 倍（>=54px），实际 ${rowHeight}px`)
      const rowIconOk = await page.waitForFunction(
        `Boolean(document.querySelector('.cc-space-row[data-space-id="${state.spaceId}"] .cc-space-icon--custom .cc-space-icon__img') && document.querySelector('.cc-space-row[data-space-id="${state.ordinaryId}"] .cc-space-icon--default'))`,
        { timeoutMs: 15_000, label: '列表视图左侧同步渲染自定义图标与默认占位图标' },
      )
      assert.equal(rowIconOk, true)
      await page.dragBetween(
        `.cc-space-row[data-space-id="${state.spaceId}"]`,
        `.cc-space-row[data-space-id="${state.ordinaryId}"]`,
      )
      await page.waitForFunction(
        `JSON.stringify(${rowOrderExpr}) === ${JSON.stringify(JSON.stringify([state.spaceId, state.ordinaryId, state.folderId, state.unbornId]))}`,
        { timeoutMs: 15_000, label: '列表拖拽后顺序恢复' },
      )
      await page.navigate(`${baseUrl}/`, { timeoutMs: 45_000 })
      await page.waitForFunction(
        `JSON.stringify(${rowOrderExpr}) === ${JSON.stringify(JSON.stringify([state.spaceId, state.ordinaryId, state.folderId, state.unbornId]))}`,
        { timeoutMs: 30_000, label: '刷新后列表视图偏好与拖拽顺序均保持持久化' },
      )

      // 切回卡片视图以供后续整卡点击校验。
      await page.clickByText('.cc-segmented__item', '卡片')
      await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
        timeoutMs: 15_000,
        label: '切回卡片视图',
      })

      // 点进普通非 Git 文件夹：只显示「文件」页签，并验证按需文件监听在磁盘变化时原地自动刷新（保留展开与选中状态）。
      await page.clickByText('.cc-card__header', state.folderName)
      await page.waitForFunction(
        'document.querySelector(".cc-files-bar__root-tag")?.textContent?.includes("文件夹根目录")',
        { timeoutMs: 30_000, label: '普通文件夹详情直入文件视图并显示文件夹根目录' },
      )
      const folderTabs = await page.evaluate(
        `[...document.querySelectorAll('.cc-tabs__tab')].map(n => (n.textContent || '').trim())`,
      )
      assert.deepEqual(folderTabs, ['文件'], `普通文件夹只应显示文件页签，实际：${JSON.stringify(folderTabs)}`)
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "docs")',
        { timeoutMs: 30_000, label: '普通文件夹目录树列出 docs' },
      )
      await page.clickByText('.cc-files-tree__row', 'docs')
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "hello.md")',
        { timeoutMs: 30_000, label: '普通文件夹展开 docs 看到 hello.md' },
      )
      await page.clickByText('.cc-files-tree__row', 'hello.md')
      await page.waitForFunction(
        'document.querySelector(".cc-files-code")?.textContent?.includes("普通文件夹演示")',
        { timeoutMs: 30_000, label: '普通文件夹成功预览文件内容' },
      )
      // 不点击手动刷新：直接在磁盘上修改 hello.md 并新增 live-added.md，验证文件页自动原地刷新！
      fs.writeFileSync(
        path.join(state.folderRoot, 'docs', 'hello.md'),
        '# 普通文件夹演示\n\n按需监听已自动原地刷新正文！\n',
        'utf8',
      )
      fs.writeFileSync(path.join(state.folderRoot, 'docs', 'live-added.md'), '# 新增文件\n', 'utf8')
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "live-added.md")',
        { timeoutMs: 15_000, label: '磁盘新增文件后已展开目录树自动原地出现 live-added.md' },
      )
      await page.waitForFunction(
        'document.querySelector(".cc-files-code")?.textContent?.includes("按需监听已自动原地刷新正文")',
        { timeoutMs: 15_000, label: '磁盘修改当前预览文件后正文自动原地更新' },
      )
      await page.clickByText('.cc-space-sidebar button', '总览')
      await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
        timeoutMs: 30_000,
        label: '返回总览页',
      })

      // 点进 0 提交空仓库：绝不出现红色「检测到工作树异常」横幅，且切到 Git 页签显示温和「尚无提交记录」空态。
      await page.clickByText('.cc-card__header', state.unbornName)
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "draft.txt")',
        { timeoutMs: 30_000, label: '0 提交空仓库文件页正常列出磁盘文件' },
      )
      const hasProblemsBanner = await page.evaluate('Boolean(document.querySelector(".cc-problems"))')
      assert.equal(hasProblemsBanner, false, '0 提交空仓库不得显示红色「检测到工作树异常」横幅')
      await page.clickByText('.cc-tabs__tab', 'Git')
      await page.waitForFunction(
        'document.querySelector(".cc-content")?.textContent?.includes("当前分支尚无提交记录")',
        { timeoutMs: 15_000, label: '0 提交空仓库 Git 页展示温和空态提示' },
      )
      await page.clickByText('.cc-space-sidebar button', '总览')
      await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
        timeoutMs: 30_000,
        label: '从 0 提交空仓库返回总览页',
      })

      reporter.fact('overview', {
        devSpace: state.spaceName,
        ordinaryRepo: state.ordinaryName,
        url: baseUrl,
        topbarSearchCenterDeltaPx: centerDelta,
        listRowHeightPx: rowHeight,
      })
    })

    await reporter.step('2/6 整卡点击进入详情、显示仓库专属左侧侧边栏（仅文件与 Git）且默认停在文件页签', async () => {
      // 刻意点击卡片顶部标题区（.cc-card__header），验证整张卡片均可点击。
      await page.clickByText('.cc-card__header', state.spaceName)
      await page.waitForFunction(
        'document.querySelectorAll(".cc-space-sidebar .cc-tabs__tab").length === 2',
        { timeoutMs: 30_000, label: '空间详情侧边栏仅含文件与 Git 两个页签' },
      )
      const tabLabels = await page.evaluate(
        `[...document.querySelectorAll('.cc-space-sidebar .cc-tabs__tab')].map(n => (n.textContent || '').trim())`,
      )
      assert.deepEqual(tabLabels, ['文件', 'Git'], `空间侧边栏页签应仅含文件与 Git：${JSON.stringify(tabLabels)}`)
      const activeTab = await page.textContent('.cc-space-sidebar .cc-tabs__tab--active')
      assert.equal(activeTab?.trim(), '文件', '刚进入仓库详情应默认停留在文件页签')
      await page.waitForFunction('Boolean(document.querySelector(".cc-files-tab"))', {
        timeoutMs: 30_000,
        label: '默认展示文件标签页',
      })
      await page.waitForFunction(
        'Boolean(document.querySelector(".cc-space-sidebar .cc-space-icon--custom .cc-space-icon__img"))',
        { timeoutMs: 15_000, label: '仓库专属左侧侧边栏渲染自定义 SVG 图标' },
      )
      // 校验文件视图工具区（自定义下拉、显示忽略目录、刷新与路径面包屑）归入仓库左侧侧边栏，全区无原生 <select>。
      const spaceSidebarCheck = await page.evaluate(`(() => {
        const sidebar = document.querySelector('.cc-space-sidebar');
        const main = document.querySelector('.cc-space-main');
        return {
          filesBarInSidebar: Boolean(sidebar?.querySelector('.cc-files-bar')),
          filesBarInMain: Boolean(main?.querySelector('.cc-files-bar')),
          crumbInSidebar: Boolean(sidebar?.querySelector('.cc-files-crumb')),
          customPickerInSidebar: Boolean(sidebar?.querySelector('.cc-files-bar__picker .cc-select__trigger')),
          nativeSelectCount: document.querySelectorAll('.cc-space-layout select').length,
          verticalTabs: Boolean(sidebar?.querySelector('.cc-tabs--vertical')),
        };
      })()`)
      assert.deepEqual(spaceSidebarCheck, {
        filesBarInSidebar: true,
        filesBarInMain: false,
        crumbInSidebar: true,
        customPickerInSidebar: true,
        nativeSelectCount: 0,
        verticalTabs: true,
      })
      reporter.fact('tabs', { tabLabels, activeTab: activeTab?.trim() })
    })

    await reporter.step('3/6 文件目录树、编辑与 Ctrl+S 保存及外部修改冲突二选一', async () => {
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "worktrees")',
        { timeoutMs: 30_000, label: '目录根目录列出 worktrees' },
      )
      // 校验多仓库文件视图使用自绘分组下拉（带阴影浮层）、动画开关且树内无内联折叠行。
      const filesSelectInfo = await page.inspectSelectPopover('.cc-files-bar__picker .cc-select__trigger')
      assert.equal(filesSelectInfo.groupLabels.length, 2, `多仓库文件视图应按 2 个子仓库分组：${JSON.stringify(filesSelectInfo)}`)
      assert.notEqual(filesSelectInfo.boxShadow, 'none', '自绘下拉浮层应带柔和阴影')
      const filesUiCheck = await page.evaluate(`(() => ({
        hasSwitchTrack: Boolean(document.querySelector('.cc-space-sidebar .cc-switch__track')),
        hasInlineFoldedRow: Boolean(document.querySelector('.cc-files-tree__folded')),
      }))()`)
      assert.deepEqual(filesUiCheck, {
        hasSwitchTrack: true,
        hasInlineFoldedRow: false,
      })

      // 切到第二独立子仓库 docs-repo 工作树，验证独立文件树隔离。
      await page.chooseSelectOption(
        '.cc-files-bar__picker .cc-select__trigger',
        `target:${state.secondRepoId}\u0000${state.secondBranch}`,
      )
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "guide.md")',
        { timeoutMs: 30_000, label: '第二子仓库 docs-repo 列出 guide.md' },
      )

      await page.chooseSelectOption(
        '.cc-files-bar__picker .cc-select__trigger',
        `target:${state.primaryRepoId}\u0000${state.branch}`,
      )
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
        'document.querySelector(".cc-files-editor__input")?.value?.includes("演示分支")',
        { timeoutMs: 30_000, label: '工作树实时文本文件进入可编辑代码视图' },
      )
      // 校验预览头部收紧为单行：移除重复的文件名次行，大小与行数紧跟来源徽标右侧。
      const previewHeaderLayout = await page.evaluate(`(() => {
        const titleStats = document.querySelector('.cc-files-preview__title-row .cc-files-preview__stats');
        const hasRedundantMetaRow = Boolean(document.querySelector('.cc-files-preview__meta'));
        const headRect = document.querySelector('.cc-files-preview__head')?.getBoundingClientRect();
        const badgeRect = document.querySelector('.cc-files-preview__title-row .cc-badge')?.getBoundingClientRect();
        const statsRect = titleStats?.getBoundingClientRect();
        return {
          inTitleRow: Boolean(titleStats && /\\d+\\s*行/.test(titleStats.textContent || '')),
          hasRedundantMetaRow,
          compactHeadHeight: Boolean(headRect && headRect.height <= 56),
          alignedRightOfBadge: Boolean(badgeRect && statsRect && statsRect.left >= badgeRect.right - 2 && Math.abs(statsRect.top - badgeRect.top) <= 12),
        };
      })()`)
      assert.deepEqual(previewHeaderLayout, {
        inTitleRow: true,
        hasRedundantMetaRow: false,
        compactHeadHeight: true,
        alignedRightOfBadge: true,
      })

      const featureFile = path.join(state.worktree, 'notes', 'feature.md')
      const setEditorValue = async nextValue => {
        await page.evaluate(`(() => {
          const el = document.querySelector('.cc-files-editor__input');
          if (!el) throw new Error('找不到文件编辑框');
          const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set;
          setter.call(el, ${JSON.stringify(nextValue)});
          el.dispatchEvent(new Event('input', { bubbles: true }));
        })()`)
      }
      const pressCtrlS = async () => {
        await page.evaluate(`(() => {
          const el = document.querySelector('.cc-files-editor__input');
          if (!el) throw new Error('找不到文件编辑框');
          el.focus();
          el.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
        })()`)
      }

      // 1. 直接编辑并按 Ctrl+S 保存落盘。
      const savedText = '# 演示分支\n\n通过客户端 Ctrl+S 保存的内容。\n'
      await setEditorValue(savedText)
      await page.waitForFunction(
        'document.querySelector(".cc-files-preview__head")?.textContent?.includes("未保存")',
        { timeoutMs: 10_000, label: '编辑后显示未保存标记' },
      )
      await pressCtrlS()
      await page.waitForFunction(
        '!document.querySelector(".cc-files-preview__head")?.textContent?.includes("未保存")',
        { timeoutMs: 15_000, label: 'Ctrl+S 保存后清除未保存标记' },
      )
      assert.equal(fs.readFileSync(featureFile, 'utf8'), savedText, 'Ctrl+S 保存的内容必须真实写入磁盘')

      // 2. 未保存期间磁盘被外部改动：草稿不被覆盖，Ctrl+S 弹出版本对比模态窗；先测「采用磁盘版本」。
      const draftBeforeExternal = '# 演示分支\n\n本地草稿 A（准备对比）\n'
      const externalTextA = '# 演示分支\n\n外部程序写入的版本 A\n'
      await setEditorValue(draftBeforeExternal)
      await page.waitForFunction(
        'document.querySelector(".cc-files-preview__head")?.textContent?.includes("未保存")',
        { timeoutMs: 10_000, label: '二次编辑进入未保存态' },
      )
      fs.writeFileSync(featureFile, externalTextA, 'utf8')
      await page.waitForFunction(
        'document.querySelector(".cc-files-preview__head")?.textContent?.includes("磁盘已有外部改动")',
        { timeoutMs: 12_000, label: '未保存期间感知外部磁盘改动' },
      )
      assert.equal(
        await page.evaluate('document.querySelector(".cc-files-editor__input")?.value'),
        draftBeforeExternal,
        '外部改动不得覆盖用户尚未保存的本地草稿',
      )
      await pressCtrlS()
      await page.waitForFunction(
        `(() => {
          const box = document.querySelector('.cc-file-conflict__diff');
          if (!box) return false;
          const collect = node => {
            let text = node.textContent || '';
            if (node.shadowRoot) text += collect(node.shadowRoot);
            for (const el of node.querySelectorAll ? node.querySelectorAll('*') : []) {
              if (el.shadowRoot) text += collect(el.shadowRoot);
            }
            return text;
          };
          const text = collect(box);
          return text.includes('外部程序写入的版本 A') && text.includes('本地草稿 A');
        })()`,
        { timeoutMs: 15_000, label: '冲突模态窗左右展示磁盘最新与本地草稿差异' },
      )
      await page.clickByText('.cc-dialog__footer button', '采用磁盘版本')
      await page.waitForFunction(
        '!document.querySelector(".cc-file-conflict") && document.querySelector(".cc-files-editor__input")?.value?.includes("外部程序写入的版本 A")',
        { timeoutMs: 15_000, label: '选择采用磁盘版本后关闭弹窗并同步为磁盘内容' },
      )

      // 3. 再次制造冲突并测试「保留我的版本并覆盖」。
      const myFinalDraft = '# 演示分支\n\n最终保留的客户端版本 B\n'
      const externalTextB = '# 演示分支\n\n外部程序写入的版本 B\n'
      await setEditorValue(myFinalDraft)
      fs.writeFileSync(featureFile, externalTextB, 'utf8')
      await pressCtrlS()
      await page.waitForFunction(
        'Boolean(document.querySelector(".cc-file-conflict"))',
        { timeoutMs: 15_000, label: '二次冲突弹出版本对比模态窗' },
      )
      await page.clickByText('.cc-dialog__footer button', '保留我的版本并覆盖')
      await page.waitForFunction(
        '!document.querySelector(".cc-file-conflict") && !document.querySelector(".cc-files-preview__head")?.textContent?.includes("未保存")',
        { timeoutMs: 15_000, label: '选择保留我的版本并覆盖后完成保存' },
      )
      assert.equal(fs.readFileSync(featureFile, 'utf8'), myFinalDraft, '选择保留我的版本后磁盘应为客户端版本')

      // 4. 切到层级下钻浏览模式（与树状模式共存）：点击文件夹下钻、顶部下拉面包屑回跳与前进后退、再切回树状模式。
      await page.clickByText('.cc-files-pane-head .cc-segmented__item', '层级')
      await page.waitForFunction(
        'Boolean(document.querySelector(".cc-drilldown-crumb")) && document.querySelector(".cc-drilldown-crumb__label")?.textContent === "notes"',
        { timeoutMs: 15_000, label: '切换至层级模式后自动定位到当前文件所在目录 notes' },
      )
      await page.clickSelector('.cc-drilldown-crumb')
      await page.waitForFunction(
        'document.querySelectorAll(".cc-drilldown-menu__item").length === 2',
        { timeoutMs: 10_000, label: '下拉面包屑展开祖先路径（根与 notes）' },
      )
      await page.clickSelector('.cc-drilldown-menu__item:first-child')
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-drilldown-row__name")].some(node => node.textContent === "notes")',
        { timeoutMs: 15_000, label: '通过下拉面包屑回到根目录并展示子文件夹 notes' },
      )
      await page.clickByText('.cc-drilldown-row', 'notes')
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-drilldown-row__name")].some(node => node.textContent === "feature.md")',
        { timeoutMs: 15_000, label: '点击文件夹 notes 下钻进入并列出 feature.md' },
      )
      await page.clickSelector('.cc-drilldown-nav__btn[aria-label="后退"]')
      await page.waitForFunction(
        '[...document.querySelectorAll(".cc-drilldown-row__name")].some(node => node.textContent === "notes")',
        { timeoutMs: 15_000, label: '点击后退返回根目录' },
      )
      await page.clickByText('.cc-files-pane-head .cc-segmented__item', '树状')
      await page.waitForFunction(
        'Boolean(document.querySelector(".cc-files-tree"))',
        { timeoutMs: 15_000, label: '切回树状展开收起模式正常共存' },
      )

      // 5. 切到未检出本地分支：应切换为严格只读 Git 快照模式。
      await page.chooseSelectOption(
        '.cc-files-bar__picker .cc-select__trigger',
        `target:${state.primaryRepoId}\u0000${state.uncheckedBranch}`,
      )
      await page.waitForFunction(
        'document.querySelector(".cc-files-bar")?.textContent?.includes("Git 快照")',
        { timeoutMs: 30_000, label: '未检出分支显示 Git 快照标记' },
      )
      await page.clickByText('.cc-files-tree__row', 'README.md')
      await page.waitForFunction(
        'Boolean(document.querySelector(".cc-files-code__table")) && !document.querySelector(".cc-files-editor__input")',
        { timeoutMs: 15_000, label: '未检出分支 Git 快照保持严格只读表格视图' },
      )
      reporter.fact('files', { branch: state.branch, uncheckedBranch: state.uncheckedBranch })
    })

    await reporter.step('4/6 只读 Git 视图（中栏顶部控制区、自绘下拉、改动与提交历史）', async () => {
      await page.clickByText('.cc-tabs__tab', 'Git')
      await page.waitForFunction('Boolean(document.querySelector(".cc-git-tab"))', { timeoutMs: 30_000, label: 'Git 标签页' })
      // 校验 Git 控制区已迁至中栏 .cc-git__side 顶部、左栏不残留控制区，且全区零原生 <select>。
      await page.waitForFunction(
        'Boolean(document.querySelector(".cc-git__side-controls .cc-select__trigger[aria-label=\\"选择子仓库\\"]")) && Boolean(document.querySelector(".cc-git__side-controls .cc-select__trigger[aria-label=\\"选择分支\\"]"))',
        { timeoutMs: 30_000, label: 'Git 中栏顶部出现自绘子仓库与分支选择器' },
      )
      const gitLayoutCheck = await page.evaluate(`(() => {
        const sidebar = document.querySelector('.cc-space-sidebar');
        const side = document.querySelector('.cc-git__side');
        const controls = side?.querySelector('.cc-git__side-controls');
        const body = side?.querySelector('.cc-git__side-body');
        const controlsRect = controls?.getBoundingClientRect();
        const bodyRect = body?.getBoundingClientRect();
        return {
          sidebarHasGitControls: Boolean(sidebar?.querySelector('.cc-git-tab__bar, .cc-git__picker')),
          controlsInMiddleSide: Boolean(controls && body),
          controlsAboveBody: Boolean(controlsRect && bodyRect && controlsRect.bottom <= bodyRect.top + 2),
          hasCustomBranchSelect: Boolean(controls?.querySelector('.cc-select__trigger[aria-label="选择分支"]')),
          nativeSelectCount: document.querySelectorAll('.cc-space-layout select').length,
        };
      })()`)
      assert.deepEqual(gitLayoutCheck, {
        sidebarHasGitControls: false,
        controlsInMiddleSide: true,
        controlsAboveBody: true,
        hasCustomBranchSelect: true,
        nativeSelectCount: 0,
      })

      await page.chooseSelectOption('.cc-select__trigger[aria-label="选择子仓库"]', state.primaryRepoId)
      const primaryBranches = await page.inspectSelectPopover('.cc-select__trigger[aria-label="选择分支"]')
      assert.ok(primaryBranches.values.includes(state.branch), `主仓分支下拉应含 ${state.branch}`)
      assert.ok(primaryBranches.values.includes(state.uncheckedBranch), `主仓分支下拉应含 ${state.uncheckedBranch}`)
      assert.notEqual(primaryBranches.boxShadow, 'none', '分支自绘下拉浮层应有明显阴影')

      await page.chooseSelectOption('.cc-select__trigger[aria-label="选择分支"]', state.branch)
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
      // 在保持选中同一个未暂存文件且不点击任何按钮的前提下继续写入磁盘，验证单仓内 diff 自动实时刷新。
      fs.appendFileSync(path.join(state.worktree, 'dirty', 'modify-unstaged.txt'), '\nLIVE_DIFF_REALTIME_LINE\n', 'utf8')
      await page.waitForFunction(
        `(() => {
          const host = document.querySelector('.cc-git__main');
          if (!host) return false;
          const collect = node => {
            let text = node.textContent || '';
            if (node.shadowRoot) text += collect(node.shadowRoot);
            for (const el of node.querySelectorAll ? node.querySelectorAll('*') : []) {
              if (el.shadowRoot) text += collect(el.shadowRoot);
            }
            return text;
          };
          return collect(host).includes('LIVE_DIFF_REALTIME_LINE');
        })()`,
        { timeoutMs: 12_000, label: '正在查看的未暂存文件 diff 随磁盘改动自动实时更新' },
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
      await page.chooseSelectOption('.cc-select__trigger[aria-label="选择分支"]', state.uncheckedBranch)
      await page.waitForFunction('Boolean(document.querySelector(".cc-git-history__list li"))', {
        timeoutMs: 30_000,
        label: '未检出分支提交历史',
      })

      // 切到第二独立子仓库 docs-repo：应展示该子仓库的分支与提交历史。
      await page.chooseSelectOption('.cc-select__trigger[aria-label="选择子仓库"]', state.secondRepoId)
      await page.waitForFunction(
        `document.querySelector('.cc-select__trigger[aria-label="选择分支"]')?.getAttribute('data-select-value') === ${JSON.stringify(state.secondBranch)}`,
        { timeoutMs: 30_000, label: '切换至第二子仓库后分支下拉更新为 docs-main' },
      )
      await page.clickByText('.cc-segmented__item', '提交历史')
      await page.waitForFunction(
        'document.querySelector(".cc-git-history__list")?.textContent?.includes("文档仓：初始提交")',
        { timeoutMs: 30_000, label: '第二子仓库提交历史正确加载' },
      )
      reporter.fact('git', { branch: state.branch, uncheckedBranch: state.uncheckedBranch, secondRepo: state.secondRepoId })
    })

    await reporter.step('5/6 全局浏览偏好设置与单仓库级别独立记忆持久化', async () => {
      await verifyBrowsePreferencesStep({ page, baseUrl, state, reporter })
    })

    await reporter.step('6/6 顶栏齿轮进入连接设置、只显示打码 Key 与最终诊断', async () => {
      await page.clickSelector('.cc-topbar__settings-btn')
      await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent === "连接设置"', {
        timeoutMs: 30_000,
        label: '连接设置页',
      })
      const settingsLayout = await page.evaluate(`(() => ({
        hasSpaceSidebar: Boolean(document.querySelector('.cc-space-sidebar')),
        gearActive: Boolean(document.querySelector('.cc-topbar__settings-btn--active')),
      }))()`)
      assert.deepEqual(settingsLayout, { hasSpaceSidebar: false, gearActive: true })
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
        `eucli-repodesk-backend${process.platform === 'win32' ? '.exe' : ''}`,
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
