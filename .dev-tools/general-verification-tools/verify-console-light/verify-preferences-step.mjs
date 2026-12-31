import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'

import { verifyMediaPreviewStep } from './verify-media-step.mjs'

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

  // 2. 在 plain-notes 内开启「显示忽略目录」、切换至「层级」并下钻到 docs（侧边栏不再展示冗余独立记忆提示条）。
  await page.clickSelector('.cc-files-toggle-card .cc-switch')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-files-toggle-card input[role=\\"switch\\"]")?.checked) && !document.querySelector(".cc-files-memory-bar")',
    { timeoutMs: 10_000, label: 'plain-notes 开启忽略目录且侧边栏无多余记忆提示条' },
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

  // 7. 先前在步骤 3 独立切回「树状」的 project-workspace 仍保留自己的树状覆盖不被全局默认覆盖，且侧边栏保持洁净。
  await page.clickByText('.cc-space-sidebar button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '返回总览进入 project-workspace',
  })
  await page.clickByText('.cc-card__header', state.spaceName)
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-files-tree")) && !document.querySelector(".cc-files-memory-bar")',
    { timeoutMs: 30_000, label: '已自定义仓库 project-workspace 保留独立树状记忆且侧边栏无冗余提示条' },
  )

  // 8. 核验 preferences.json 真实落盘并在设置页执行「全部恢复跟随全局默认」，随后确认 project-workspace 立刻跟随全局切换为层级模式。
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
  await page.clickByText('.cc-card__header', state.spaceName)
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-drilldown-crumb"))',
    { timeoutMs: 30_000, label: '全部恢复后 project-workspace 立刻跟随全局默认进入层级模式' },
  )
  await page.clickByText('.cc-space-sidebar button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '返回总览准备校验打开文件夹',
  })

  // 9. 校验总览卡片、列表行与仓库左侧侧边栏的「打开文件夹」按钮（点击不误触进入仓库，并真实落到对应目录）。
  const readOpenedFolders = () => {
    if (!state.openFolderRecord || !fs.existsSync(state.openFolderRecord)) return []
    return fs
      .readFileSync(state.openFolderRecord, 'utf8')
      .split(/\r?\n/)
      .map(line => line.trim())
      .filter(Boolean)
  }
  const waitOpenedCount = async (expectedCount, label) => {
    const deadline = Date.now() + 10_000
    while (Date.now() < deadline) {
      if (readOpenedFolders().length >= expectedCount) return readOpenedFolders()
      await new Promise(resolve => setTimeout(resolve, 80))
    }
    throw new Error(`等待打开文件夹记录超时（${label}），当前记录：${JSON.stringify(readOpenedFolders())}`)
  }

  const baseCount = readOpenedFolders().length
  await page.clickSelector(`.cc-card[data-space-id="${state.spaceId}"] .cc-icon-action`)
  const afterCard = await waitOpenedCount(baseCount + 1, '卡片打开文件夹')
  assert.equal(afterCard.at(-1), path.normalize(state.spaceRoot), '卡片打开文件夹按钮应打开对应仓库根目录')
  assert.equal(
    await page.evaluate('document.querySelectorAll(".cc-card").length'),
    4,
    '点击卡片上的打开文件夹按钮不得冒泡误入仓库详情',
  )

  await page.clickByText('.cc-segmented__item', '列表')
  await page.waitForFunction(`document.querySelectorAll('.cc-space-row').length === 4`, {
    timeoutMs: 15_000,
    label: '切换到列表视图校验打开文件夹按钮',
  })
  await page.clickSelector(`.cc-space-row[data-space-id="${state.folderId}"] .cc-icon-action`)
  const afterRow = await waitOpenedCount(baseCount + 2, '列表行打开文件夹')
  assert.equal(afterRow.at(-1), path.normalize(state.folderRoot), '列表行打开文件夹按钮应打开对应目录')
  assert.equal(
    await page.evaluate('document.querySelectorAll(".cc-space-row").length'),
    4,
    '点击列表行上的打开文件夹按钮不得冒泡误入详情',
  )

  await page.clickByText('.cc-segmented__item', '卡片')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 15_000,
    label: '切回卡片视图准备进仓测侧边栏打开文件夹',
  })
  await page.clickByText('.cc-card__header', state.spaceName)
  await page.waitForFunction('Boolean(document.querySelector(".cc-space-sidebar__open-folder"))', {
    timeoutMs: 30_000,
    label: '仓库左侧侧边栏展示打开文件夹按钮',
  })
  await page.clickSelector('.cc-space-sidebar__open-folder')
  const afterSidebar = await waitOpenedCount(baseCount + 3, '仓库侧边栏打开文件夹')
  assert.equal(afterSidebar.at(-1), path.normalize(state.spaceRoot), '仓库左侧侧边栏打开文件夹应打开当前仓库根目录')

  // 10. 校验代码区自动折行开关与 Git Diff 三种对比排布（行内统一默认 / 上下分栏 / 左右分栏）+ 自动折行实时生效。
  await page.clickByText('.cc-tabs__tab', 'Git')
  await page.waitForFunction('Boolean(document.querySelector(".cc-git-tab"))', {
    timeoutMs: 30_000,
    label: '切入 Git 标签校验三种 Diff 布局与自动折行',
  })
  await page.chooseSelectOption('.cc-select__trigger[aria-label="选择子仓库"]', state.primaryRepoId)
  await page.chooseSelectOption('.cc-select__trigger[aria-label="选择分支"]', state.branch)
  await page.clickByText('.cc-git__side-controls .cc-segmented__item', '未提交改动')
  await page.waitForFunction(
    '[...document.querySelectorAll(".cc-git-history__file")].some(node => node.textContent.includes("dirty/modify-unstaged.txt"))',
    { timeoutMs: 30_000, label: '未暂存文件行就绪' },
  )
  await page.clickByText('.cc-git-history__file', 'dirty/modify-unstaged.txt')
  await page.waitForFunction('Boolean(document.querySelector(".cc-git-diff-toolbar"))', {
    timeoutMs: 30_000,
    label: 'Diff 顶部工具栏出现',
  })

  const diffToolbarOrder = await page.evaluate(
    `[...document.querySelectorAll('.cc-git-diff-toolbar .cc-segmented__item')].map(n => (n.textContent || '').trim())`,
  )
  assert.deepEqual(
    diffToolbarOrder,
    ['行内统一', '上下分栏', '左右分栏'],
    `Diff 布局切换顺序应为 行内统一(默认) / 上下分栏 / 左右分栏，实际：${JSON.stringify(diffToolbarOrder)}`,
  )
  const initialDiffState = await page.evaluate(`(() => {
    const body = document.querySelector('.cc-git-filelist-body');
    const wrapBtn = document.querySelector('.cc-git-diff-toolbar .cc-wrap-toggle');
    return {
      layout: body?.getAttribute('data-diff-layout'),
      wordWrap: body?.getAttribute('data-word-wrap'),
      wrapPressed: wrapBtn?.getAttribute('aria-pressed'),
    };
  })()`)
  assert.deepEqual(initialDiffState, {
    layout: 'unified',
    wordWrap: 'true',
    wrapPressed: 'true',
  })

  const inspectShadowDiff = async () =>
    page.evaluate(`(() => {
      const host = document.querySelector('.cc-git-filelist-body');
      if (!host) return null;
      const found = { diffTypes: [], overflows: [] };
      const walk = root => {
        for (const el of root.querySelectorAll ? root.querySelectorAll('*') : []) {
          const dt = el.getAttribute?.('data-diff-type');
          const ov = el.getAttribute?.('data-overflow');
          if (dt) found.diffTypes.push(dt);
          if (ov) found.overflows.push(ov);
          if (el.shadowRoot) walk(el.shadowRoot);
        }
      };
      walk(host);
      return found;
    })()`)

  await page.waitForFunction(
    `(() => {
      const host = document.querySelector('.cc-git-filelist-body');
      if (!host) return false;
      let okSingle = false;
      let okWrap = false;
      const walk = root => {
        for (const el of root.querySelectorAll ? root.querySelectorAll('*') : []) {
          if (el.getAttribute?.('data-diff-type') === 'single') okSingle = true;
          if (el.getAttribute?.('data-overflow') === 'wrap') okWrap = true;
          if (el.shadowRoot) walk(el.shadowRoot);
        }
      };
      walk(host);
      return okSingle && okWrap;
    })()`,
    { timeoutMs: 15_000, label: '默认 Diff 以行内统一 + 软折行渲染' },
  )

  // 切到「上下分栏」：验证上旧下新双面板垂直堆叠。
  await page.clickByText('.cc-git-diff-toolbar .cc-segmented__item', '上下分栏')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-git-stacked [data-diff-pane=\\"old\\"]")) && Boolean(document.querySelector(".cc-git-stacked [data-diff-pane=\\"new\\"]"))',
    { timeoutMs: 15_000, label: '上下分栏渲染变更前与变更后双面板' },
  )
  const stackedOrder = await page.evaluate(`(() => {
    const oldRect = document.querySelector('.cc-git-stacked [data-diff-pane="old"]')?.getBoundingClientRect();
    const newRect = document.querySelector('.cc-git-stacked [data-diff-pane="new"]')?.getBoundingClientRect();
    return Boolean(oldRect && newRect && oldRect.height >= 80 && newRect.height >= 80 && oldRect.bottom <= newRect.top + 4);
  })()`)
  assert.equal(stackedOrder, true, '上下分栏应将旧版本置于上侧、新版本置于下侧')

  // 切到「左右分栏」并关闭自动折行，验证底层切回 split + scroll。
  await page.clickByText('.cc-git-diff-toolbar .cc-segmented__item', '左右分栏')
  await page.clickSelector('.cc-git-diff-toolbar .cc-wrap-toggle')
  await page.waitForFunction(
    'document.querySelector(".cc-git-filelist-body")?.getAttribute("data-diff-layout") === "split" && document.querySelector(".cc-git-filelist-body")?.getAttribute("data-word-wrap") === "false"',
    { timeoutMs: 15_000, label: '切换至左右分栏并关闭自动折行' },
  )
  await page.waitForFunction(
    `(() => {
      const host = document.querySelector('.cc-git-filelist-body');
      if (!host) return false;
      let okSplit = false;
      let okScroll = false;
      const walk = root => {
        for (const el of root.querySelectorAll ? root.querySelectorAll('*') : []) {
          if (el.getAttribute?.('data-diff-type') === 'split') okSplit = true;
          if (el.getAttribute?.('data-overflow') === 'scroll') okScroll = true;
          if (el.shadowRoot) walk(el.shadowRoot);
        }
      };
      walk(host);
      return okSplit && okScroll;
    })()`,
    { timeoutMs: 15_000, label: '左右分栏与关闭折行同步落到底层渲染' },
  )
  const shadowAfterSplit = await inspectShadowDiff()
  assert.ok(shadowAfterSplit?.diffTypes.includes('split'))
  assert.ok(shadowAfterSplit?.overflows.includes('scroll'))

  // 切回文件页签，验证共享的自动折行开关同步生效并可一键切回开启。
  await page.clickByText('.cc-tabs__tab', '文件')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-files-tab"))',
    { timeoutMs: 15_000, label: '切回文件页签验证折行状态联动' },
  )
  await page.chooseSelectOption(
    '.cc-files-bar__picker .cc-select__trigger',
    `target:${state.primaryRepoId}\u0000${state.branch}`,
  )
  await page.waitForFunction(
    '[...document.querySelectorAll(".cc-files-tree__name, .cc-drilldown-row__name")].some(node => node.textContent === "notes")',
    { timeoutMs: 20_000, label: '文件目录列出 notes' },
  )
  await page.clickByText('.cc-files-tree__row, .cc-drilldown-row', 'notes')
  await page.waitForFunction(
    '[...document.querySelectorAll(".cc-files-tree__name, .cc-drilldown-row__name")].some(node => node.textContent === "feature.md")',
    { timeoutMs: 20_000, label: '打开 notes 看到 feature.md' },
  )
  await page.clickByText('.cc-files-tree__row, .cc-drilldown-row', 'feature.md')
  await page.waitForFunction(
    'document.querySelector(".cc-files-editor")?.getAttribute("data-word-wrap") === "false"',
    { timeoutMs: 15_000, label: '文件编辑器同步本仓库已关闭自动折行状态' },
  )
  // 校验文件列表与预览标题栏均渲染 VS Code Material 彩色矢量图标且图片真实加载，无旧字母占位。
  const fileIconsCheck = await page.evaluate(`(() => {
    const imgs = [...document.querySelectorAll('.cc-files-split img.cc-file-icon')];
    const icons = imgs.map(img => img.getAttribute('data-file-icon'));
    const allLoaded = imgs.length > 0 && imgs.every(img => img.complete && img.naturalWidth > 0);
    return {
      hasLegacyGlyph: Boolean(document.querySelector('.cc-files-tree__glyph')),
      allLoaded,
      hasMarkdownIcon: icons.includes('markdown'),
      previewHasIcon: Boolean(document.querySelector('.cc-files-preview__title-row img.cc-file-icon')),
    };
  })()`)
  assert.deepEqual(fileIconsCheck, {
    hasLegacyGlyph: false,
    allLoaded: true,
    hasMarkdownIcon: true,
    previewHasIcon: true,
  })
  await page.clickSelector('.cc-files-preview__actions .cc-wrap-toggle')
  await page.waitForFunction(
    'document.querySelector(".cc-files-editor")?.getAttribute("data-word-wrap") === "true" && document.querySelectorAll(".cc-files-editor__mirror-row").length >= 1',
    { timeoutMs: 15_000, label: '文件编辑器重新开启软折行并渲染等宽镜像行号槽' },
  )
  // 校验 Shiki 语法高亮已在代码编辑器中生效并输出彩色语法 token。
  await page.waitForFunction(
    'document.querySelector(".cc-files-editor")?.getAttribute("data-highlighted") === "true" && document.querySelectorAll(".cc-files-editor__mirror-text span[style*=\\"color\\"]").length >= 1',
    { timeoutMs: 15_000, label: '文件编辑器完成 Shiki 语法着色并渲染彩色 token' },
  )

  await page.clickByText('.cc-space-sidebar button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '返回总览准备校验媒体预览',
  })

  await verifyMediaPreviewStep({ page, state, reporter })

  reporter.fact('preferences', { prefsFile, openedFolders: afterSidebar })
}
