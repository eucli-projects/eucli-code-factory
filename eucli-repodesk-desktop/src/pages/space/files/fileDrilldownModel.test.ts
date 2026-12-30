import assert from 'node:assert/strict'
import test from 'node:test'
import {
  createDrilldownNav,
  currentDirLabel,
  drilldownTrail,
  goBackDrilldown,
  goForwardDrilldown,
  navigateDrilldown,
  normalizeDirPath,
  parentDirOf,
  parseFileBrowseMode,
} from './fileDrilldownModel.ts'

void test('navigateDrilldown、goBackDrilldown 与 goForwardDrilldown 维护独立浏览历史且不污染祖先路径', () => {
  const s0 = createDrilldownNav()
  assert.deepEqual(s0, { currentDir: '', back: [], forward: [] })

  // 下钻两级：'' -> 'src' -> 'src/pages'
  const s1 = navigateDrilldown(s0, 'src')
  const s2 = navigateDrilldown(s1, '/src/pages/')
  assert.equal(s2.currentDir, 'src/pages')
  assert.deepEqual(s2.back, ['', 'src'])
  assert.deepEqual(s2.forward, [])

  // 重复跳转当前目录为幂等无操作。
  assert.equal(navigateDrilldown(s2, 'src/pages'), s2)

  // 后退再前进完整还原位置。
  const b1 = goBackDrilldown(s2)
  assert.equal(b1.currentDir, 'src')
  assert.deepEqual(b1.back, [''])
  assert.deepEqual(b1.forward, ['src/pages'])

  const f1 = goForwardDrilldown(b1)
  assert.equal(f1.currentDir, 'src/pages')
  assert.deepEqual(f1.back, ['', 'src'])
  assert.deepEqual(f1.forward, [])

  // 通过下拉面包屑回跳根目录：离开前的位置压入 back，清空 forward；祖先路径严格收敛回根。
  const backRoot = navigateDrilldown(b1, '')
  assert.equal(backRoot.currentDir, '')
  assert.deepEqual(backRoot.back, ['', 'src'])
  assert.deepEqual(backRoot.forward, [])
  assert.deepEqual(drilldownTrail(backRoot.currentDir, '仓库根目录'), [
    { path: '', label: '仓库根目录', isCurrent: true },
  ])
})

void test('drilldownTrail 与 currentDirLabel 按真实祖先层级输出且只标亮末尾当前目录', () => {
  const trail = drilldownTrail('src/pages/space', '目录根目录')
  assert.deepEqual(trail, [
    { path: '', label: '目录根目录', isCurrent: false },
    { path: 'src', label: 'src', isCurrent: false },
    { path: 'src/pages', label: 'pages', isCurrent: false },
    { path: 'src/pages/space', label: 'space', isCurrent: true },
  ])
  assert.equal(currentDirLabel('', '目录根目录'), '目录根目录')
  assert.equal(currentDirLabel('src/pages/space', '目录根目录'), 'space')
})

void test('normalizeDirPath、parentDirOf 与 parseFileBrowseMode 处理边界输入', () => {
  assert.equal(normalizeDirPath('\\a//b\\c/'), 'a/b/c')
  assert.equal(parentDirOf('README.md'), '')
  assert.equal(parentDirOf('src/pages/FilesTab.tsx'), 'src/pages')
  assert.equal(parseFileBrowseMode('drilldown'), 'drilldown')
  assert.equal(parseFileBrowseMode('tree'), 'tree')
  assert.equal(parseFileBrowseMode(null), 'tree')
  assert.equal(parseFileBrowseMode('unknown'), 'tree')
})
