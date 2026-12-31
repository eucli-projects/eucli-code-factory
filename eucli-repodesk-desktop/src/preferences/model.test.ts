import assert from 'node:assert/strict'
import test from 'node:test'
import {
  MAX_REMEMBERED_SPACES,
  clearAllSpaceMemories,
  countRememberedSpaces,
  countSpacesWithOverrides,
  defaultBrowsePreferences,
  normalizeBrowsePreferences,
  resetAllSpaceOverrides,
  resetSpaceOverrides,
  resolveSpacePreferences,
  updateGlobalDefaults,
  updateSpaceMemory,
} from './model.ts'

void test('未自定义仓库自动跟随全局默认；单仓库修改仅影响当前仓库并支持独立记忆', () => {
  let prefs = defaultBrowsePreferences()
  assert.deepEqual(resolveSpacePreferences(prefs, 'repo-a'), {
    includeIgnored: false,
    browseMode: 'tree',
    gitMode: 'changes',
    diffLayout: 'unified',
    wordWrap: true,
    fileViewChoice: '',
    drilldownDir: '',
    selectedRepoId: '',
    gitTarget: '',
    overrides: {
      includeIgnored: false,
      browseMode: false,
      gitMode: false,
      diffLayout: false,
      wordWrap: false,
    },
    hasOverrides: false,
    defaults: {
      includeIgnored: false,
      browseMode: 'tree',
      gitMode: 'changes',
      diffLayout: 'unified',
      wordWrap: true,
    },
  })

  // 仅自定义 repo-a 的显示忽略目录、层级模式与当前目录
  prefs = updateSpaceMemory(
    prefs,
    'repo-a',
    { includeIgnored: true, browseMode: 'drilldown', drilldownDir: '/src/pages/' },
    '2026-12-31T10:00:00Z',
  )
  const resolvedA = resolveSpacePreferences(prefs, 'repo-a')
  assert.equal(resolvedA.includeIgnored, true)
  assert.equal(resolvedA.browseMode, 'drilldown')
  assert.equal(resolvedA.gitMode, 'changes')
  assert.equal(resolvedA.drilldownDir, 'src/pages')
  assert.equal(resolvedA.hasOverrides, true)
  assert.deepEqual(resolvedA.overrides, {
    includeIgnored: true,
    browseMode: true,
    gitMode: false,
    diffLayout: false,
    wordWrap: false,
  })

  // repo-b 未自定义，仍保持默认
  const resolvedB = resolveSpacePreferences(prefs, 'repo-b')
  assert.equal(resolvedB.includeIgnored, false)
  assert.equal(resolvedB.browseMode, 'tree')
  assert.equal(resolvedB.hasOverrides, false)

  // 修改全局默认：未自定义的 repo-b（及 repo-a 未覆盖的 gitMode）立即生效，repo-a 已覆盖项不被冲掉
  prefs = updateGlobalDefaults(prefs, { includeIgnored: true, browseMode: 'drilldown', gitMode: 'history' })
  assert.equal(resolveSpacePreferences(prefs, 'repo-b').includeIgnored, true)
  assert.equal(resolveSpacePreferences(prefs, 'repo-b').browseMode, 'drilldown')
  assert.equal(resolveSpacePreferences(prefs, 'repo-b').gitMode, 'history')
  assert.equal(resolveSpacePreferences(prefs, 'repo-a').gitMode, 'history')

  // 把 repo-a 显式切回 tree / false，再改全局默认为 true / drilldown，repo-a 依旧坚守自己的记忆
  prefs = updateSpaceMemory(prefs, 'repo-a', { includeIgnored: false, browseMode: 'tree' }, '2026-12-31T10:01:00Z')
  prefs = updateGlobalDefaults(prefs, { includeIgnored: true, browseMode: 'drilldown' })
  assert.equal(resolveSpacePreferences(prefs, 'repo-a').includeIgnored, false)
  assert.equal(resolveSpacePreferences(prefs, 'repo-a').browseMode, 'tree')
  assert.equal(countSpacesWithOverrides(prefs), 1)
  assert.equal(countRememberedSpaces(prefs), 1)
})

void test('单仓重置、全部重置覆盖与清空全部仓库记忆的语义边界清晰', () => {
  let prefs = defaultBrowsePreferences()
  prefs = updateGlobalDefaults(prefs, { includeIgnored: true, browseMode: 'drilldown', gitMode: 'history' })
  prefs = updateSpaceMemory(
    prefs,
    'repo-a',
    { includeIgnored: false, browseMode: 'tree', drilldownDir: 'docs/api', selectedRepoId: 'sub-1' },
    '2026-12-31T10:00:00Z',
  )
  prefs = updateSpaceMemory(prefs, 'repo-b', { browseMode: 'tree' }, '2026-12-31T10:01:00Z')
  assert.equal(countSpacesWithOverrides(prefs), 2)
  assert.equal(countRememberedSpaces(prefs), 2)

  // 重置 repo-a 覆盖：repo-a 的开关与模式恢复跟随全局，浏览位置上下文仍完好保留
  prefs = resetSpaceOverrides(prefs, 'repo-a')
  const aAfter = resolveSpacePreferences(prefs, 'repo-a')
  assert.equal(aAfter.includeIgnored, true)
  assert.equal(aAfter.browseMode, 'drilldown')
  assert.equal(aAfter.hasOverrides, false)
  assert.equal(aAfter.drilldownDir, 'docs/api')
  assert.equal(aAfter.selectedRepoId, 'sub-1')
  assert.equal(countSpacesWithOverrides(prefs), 1)
  assert.equal(countRememberedSpaces(prefs), 2)

  // 全部恢复跟随全局默认：仅含覆盖项的 repo-b 被自动回收，保留上下文的 repo-a 仍在记忆表里
  prefs = resetAllSpaceOverrides(prefs)
  assert.equal(countSpacesWithOverrides(prefs), 0)
  assert.equal(countRememberedSpaces(prefs), 1)
  assert.equal(resolveSpacePreferences(prefs, 'repo-b').browseMode, 'drilldown')

  // 清空全部仓库记忆：连同目录/子仓库上下文一起清空，全局默认设置原封不动保留
  prefs = clearAllSpaceMemories(prefs)
  assert.equal(countRememberedSpaces(prefs), 0)
  assert.deepEqual(prefs.defaults, {
    includeIgnored: true,
    browseMode: 'drilldown',
    gitMode: 'history',
    diffLayout: 'unified',
    wordWrap: true,
  })
})

void test('normalizeBrowsePreferences 支持旧版 localStorage 读旧写新迁移与脏数据宽容回落', () => {
  // 首次升级尚无 defaults 时，迁移旧版 drilldown 偏好
  const migrated = normalizeBrowsePreferences({ schemaVersion: 1, dataVersion: 1 }, 'drilldown')
  assert.equal(migrated.defaults.browseMode, 'drilldown')
  assert.equal(migrated.defaults.includeIgnored, false)

  // 已有 defaults 时不再被旧版 localStorage 覆盖
  const preserved = normalizeBrowsePreferences(
    { defaults: { includeIgnored: true, browseMode: 'tree', gitMode: 'history' }, spaces: {} },
    'drilldown',
  )
  assert.equal(preserved.defaults.browseMode, 'tree')

  // 脏字段、空白 spaceId、空对象条目自动过滤，不抛错
  const sanitized = normalizeBrowsePreferences({
    defaults: { includeIgnored: 'yes', browseMode: 'invalid', gitMode: 123 },
    spaces: {
      '   ': { includeIgnored: true },
      'empty-space': { drilldownDir: '///', selectedRepoId: '   ' },
      'good-space': { includeIgnored: true, browseMode: 'drilldown', drilldownDir: '\\a//b\\', gitTarget: 'main' },
    },
  })
  assert.deepEqual(sanitized.defaults, {
    includeIgnored: false,
    browseMode: 'tree',
    gitMode: 'changes',
    diffLayout: 'unified',
    wordWrap: true,
  })
  assert.deepEqual(Object.keys(sanitized.spaces), ['good-space'])
  assert.equal(sanitized.spaces['good-space'].drilldownDir, 'a/b')
  assert.equal(sanitized.spaces['good-space'].gitTarget, 'main')
})

void test('单仓库记忆条目数受 MAX_REMEMBERED_SPACES 上限约束并淘汰最旧条目', () => {
  let prefs = defaultBrowsePreferences()
  for (let i = 0; i < MAX_REMEMBERED_SPACES + 15; i += 1) {
    const stamp = `2026-01-01T00:${String(Math.floor(i / 60)).padStart(2, '0')}:${String(i % 60).padStart(2, '0')}Z`
    prefs = updateSpaceMemory(prefs, `space-${i}`, { includeIgnored: true }, stamp)
  }
  assert.equal(countRememberedSpaces(prefs), MAX_REMEMBERED_SPACES)
  assert.equal(prefs.spaces['space-0'], undefined)
  assert.ok(prefs.spaces[`space-${MAX_REMEMBERED_SPACES + 14}`])
})
