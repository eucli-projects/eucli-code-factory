import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'

/**
 * 校验全局默认浏览偏好设置与单仓库级别独立记忆持久化闭环：
 * 1. 未自定义仓库初始遵循全局默认（隐藏忽略目录 + 树状展开）；
 * 2. 单仓切换忽略目录开关、层级模式与下钻目录后仅影响当前仓库，整页刷新后完整恢复；
 * 3. 修改全局默认后，未自定义仓库立即跟随生效，已独立自定义仓库坚守自身记忆；
 * 4. 单仓「恢复全局默认」与设置页「全部恢复跟随全局默认」均即时落盘并生效。
 */
export async function verifyBrowsePreferencesStep({ page, baseUrl, state, reporter }) {
  // 1. 返回总览并进入 plain-notes：初始跟随全局默认（关闭忽略目录、树状模式）。
  await page.clickByText('.cc-space-sidebar button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '返回总览页准备校验单仓库记忆',
  })
  await page.clickByText('.cc-card__header', state.folderName)
  await page.waitForFunction('Boolean(document.querySelector(".cc-files-tree"))', {
    timeoutMs: 30_000,
    label: 'plain-notes 初始默认使用树状浏览模式',
  })
  const initialFolderState = await page.evaluate(`({
    ignoredChecked: Boolean(document.querySelector('.cc-files-toggle-card input[role="switch"]')?.checked),
    hasMemoryBar: Boolean(document.querySelector('.cc-files-memory-bar')),
  })`)
  assert.deepEqual(initialFolderState, { ignoredChecked: false, hasMemoryBar: false })

  // 2. 在 plain-notes 内开启「显示忽略目录」、切换至「层级」并下钻到 docs。
  await page.clickSelector('.cc-files-toggle-card .cc-switch')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-files-toggle-card input[role=\\"switch\\"]")?.checked) && Boolean(document.querySelector(".cc-files-memory-bar"))',
    { timeoutMs: 10_000, label: 'plain-notes 开启忽略目录并展示单仓独立记忆提示' },
  )
  await page.clickByText('.cc-files-pane-head .cc-segmented__item', '层级')
  await page.waitForFunction(
    '[...document.querySelectorAll(".cc-drilldown-row__name")].some(node => node.textContent === "docs")',
    { timeoutMs: 15_000, label: 'plain-notes 切入层级模式列出 docs' },
  )
  await page.clickByText('.cc-drilldown-row', 'docs')
  await page.waitForFunction(
    'document.querySelector(".cc-drilldown-crumb__label")?.textContent === "docs" && [...document.querySelectorAll(".cc-drilldown-row__name")].some(node => node.textContent === "hello.md")',
    { timeoutMs: 15_000, label: 'plain-notes 层级下钻进入 docs' },
  )

  // 3. 切到另一仓库 ordinary-repo：严格隔离，仍保持全局默认（隐藏忽略目录 + 树状模式）。
  await page.clickByText('.cc-space-sidebar button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '返回总览进入 ordinary-repo',
  })
  await page.clickByText('.cc-card__header', state.ordinaryName)
  await page.waitForFunction('Boolean(document.querySelector(".cc-files-tree"))', {
    timeoutMs: 30_000,
    label: 'ordinary-repo 独立保持默认树状模式',
  })
  assert.equal(
    await page.evaluate('Boolean(document.querySelector(".cc-files-toggle-card input[role=\\"switch\\"]")?.checked)'),
    false,
    'ordinary-repo 不得被 plain-notes 的单仓设置污染',
  )

  // 4. 整页刷新重载后重进 plain-notes：验证 preferences.json 持久化完整还原开关、层级模式与 docs 目录。
  await page.navigate(`${baseUrl}/`, { timeoutMs: 45_000 })
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '刷新重载后总览就绪',
  })
  await page.clickByText('.cc-card__header', state.folderName)
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-files-toggle-card input[role=\\"switch\\"]")?.checked) && document.querySelector(".cc-drilldown-crumb__label")?.textContent === "docs" && [...document.querySelectorAll(".cc-drilldown-row__name")].some(node => node.textContent === "hello.md")',
    { timeoutMs: 30_000, label: '整页刷新后 plain-notes 完整还原显示忽略目录、层级模式与 docs 目录位置' },
  )

  // 5. 打开设置 -> 浏览偏好，修改全局默认：默认显示忽略目录 ON + 默认层级下钻。
  await page.clickSelector('.cc-topbar__settings-btn')
  await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent === "连接设置"', {
    timeoutMs: 30_000,
    label: '打开设置默认停留在连接设置',
  })
  await page.clickByText('.cc-settings-tab', '浏览偏好')
  await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent === "浏览偏好"', {
    timeoutMs: 15_000,
    label: '切换到浏览偏好分页',
  })
  await page.clickSelector('.cc-prefs-list .cc-switch')
  await page.clickByText('.cc-prefs-list .cc-segmented__item', '层级下钻')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-prefs-list input[role=\\"switch\\"]")?.checked)',
    { timeoutMs: 10_000, label: '全局默认显示忽略目录已开启' },
  )

  // 6. 未自定义过的 ordinary-repo 立即自动跟随新全局默认（显示 .git 忽略目录 + 层级模式）。
  await page.clickByText('.cc-page__header button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '从设置返回总览',
  })
  await page.clickByText('.cc-card__header', state.ordinaryName)
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-drilldown-crumb")) && Boolean(document.querySelector(".cc-files-toggle-card input[role=\\"switch\\"]")?.checked) && [...document.querySelectorAll(".cc-drilldown-row__name")].some(node => node.textContent === ".git")',
    { timeoutMs: 30_000, label: '未自定义仓库 ordinary-repo 自动跟随全局默认（层级模式并显示 .git 忽略目录）' },
  )

  // 7. 先前在步骤 3 独立切回「树状」的 project-workspace 仍保留自己的树状覆盖；点击单仓「恢复全局默认」后立刻跟随全局变为层级。
  await page.clickByText('.cc-space-sidebar button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '返回总览进入 project-workspace',
  })
  await page.clickByText('.cc-card__header', state.spaceName)
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-files-tree")) && Boolean(document.querySelector(".cc-files-memory-bar"))',
    { timeoutMs: 30_000, label: '已自定义仓库 project-workspace 保留独立树状记忆不被全局默认覆盖' },
  )
  await page.clickByText('.cc-files-memory-bar button', '恢复全局默认')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-drilldown-crumb")) && !document.querySelector(".cc-files-memory-bar")',
    { timeoutMs: 15_000, label: '单仓恢复全局默认后立刻切换为全局层级模式' },
  )

  // 8. 核验 preferences.json 真实落盘并在设置页执行「全部恢复跟随全局默认」。
  const prefsFile = path.join(state.consoleData, 'preferences.json')
  assert.equal(fs.existsSync(prefsFile), true, `浏览偏好文件应持久化在 ${prefsFile}`)
  await page.clickSelector('.cc-topbar__settings-btn')
  await page.waitForFunction('document.querySelector(".cc-page__title")?.textContent === "连接设置"', {
    timeoutMs: 30_000,
    label: '进入设置准备校验全部恢复默认',
  })
  await page.clickByText('.cc-settings-tab', '浏览偏好')
  await page.clickByText('.cc-panel button', '全部恢复跟随全局默认')
  await page.waitForFunction('Boolean(document.querySelector(".cc-dialog"))', {
    timeoutMs: 10_000,
    label: '弹出恢复全局默认确认窗',
  })
  await page.clickByText('.cc-dialog__footer button', '全部恢复默认')
  await page.waitForFunction(
    '!document.querySelector(".cc-dialog") && document.querySelector(".cc-settings-panel:not([hidden])")?.textContent?.includes("0 个仓库")',
    { timeoutMs: 15_000, label: '全部恢复后已自定义仓库计数归零' },
  )
  await page.clickByText('.cc-page__header button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '返回总览完成浏览偏好校验',
  })
  reporter.fact('preferences', { prefsFile })
}
