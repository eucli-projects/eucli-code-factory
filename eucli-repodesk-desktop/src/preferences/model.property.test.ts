import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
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

const browseModeArb = fc.constantFrom<'tree' | 'drilldown'>('tree', 'drilldown')
const gitModeArb = fc.constantFrom<'changes' | 'history'>('changes', 'history')
const diffLayoutArb = fc.constantFrom<'unified' | 'stacked' | 'split'>('unified', 'stacked', 'split')
const spaceIdArb = fc.stringMatching(/^[a-z0-9_-]{1,16}$/)

const defaultsArb = fc.record(
  {
    includeIgnored: fc.boolean(),
    browseMode: browseModeArb,
    gitMode: gitModeArb,
    diffLayout: diffLayoutArb,
    wordWrap: fc.boolean(),
  },
  { noNullPrototype: true },
)

const spacePatchArb = fc.record(
  {
    includeIgnored: fc.boolean(),
    browseMode: browseModeArb,
    gitMode: gitModeArb,
    diffLayout: diffLayoutArb,
    wordWrap: fc.boolean(),
    drilldownDir: fc.string({ maxLength: 24 }),
    selectedRepoId: fc.string({ maxLength: 12 }),
    gitTarget: fc.string({ maxLength: 12 }),
  },
  { requiredKeys: [] },
)

void test('属性：normalizeBrowsePreferences 对任意输入永不抛错且严格幂等', () => {
  fc.assert(
    fc.property(fc.anything(), fc.option(browseModeArb, { nil: undefined }), (raw, legacy) => {
      const once = normalizeBrowsePreferences(raw, legacy)
      const twice = normalizeBrowsePreferences(once, legacy)
      assert.deepEqual(twice, once)
      assert.ok(countRememberedSpaces(once) <= MAX_REMEMBERED_SPACES)
    }),
    { numRuns: 200 },
  )
})

void test('属性：不同仓库之间的独立记忆严格隔离，且全局默认变更只影响未覆盖项', () => {
  fc.assert(
    fc.property(
      defaultsArb,
      defaultsArb,
      spaceIdArb,
      spaceIdArb,
      spacePatchArb,
      (initialDefaults, nextDefaults, idA, idB, patchA) => {
        fc.pre(idA !== idB)
        let prefs = updateGlobalDefaults(defaultBrowsePreferences(), initialDefaults)
        prefs = updateSpaceMemory(prefs, idA, patchA, '2026-12-31T12:00:00Z')
        const beforeB = resolveSpacePreferences(prefs, idB)
        assert.equal(beforeB.includeIgnored, initialDefaults.includeIgnored)
        assert.equal(beforeB.browseMode, initialDefaults.browseMode)
        assert.equal(beforeB.gitMode, initialDefaults.gitMode)
        assert.equal(beforeB.hasOverrides, false)

        // 修改全局默认后：未自定义的 idB 必然全量跟随 nextDefaults；idA 显式覆盖的字段纹丝不动
        prefs = updateGlobalDefaults(prefs, nextDefaults)
        const afterA = resolveSpacePreferences(prefs, idA)
        const afterB = resolveSpacePreferences(prefs, idB)
        assert.equal(afterB.includeIgnored, nextDefaults.includeIgnored)
        assert.equal(afterB.browseMode, nextDefaults.browseMode)
        assert.equal(afterB.gitMode, nextDefaults.gitMode)
        assert.equal(afterB.diffLayout, nextDefaults.diffLayout)
        assert.equal(afterB.wordWrap, nextDefaults.wordWrap)
        if (patchA.includeIgnored !== undefined) assert.equal(afterA.includeIgnored, patchA.includeIgnored)
        else assert.equal(afterA.includeIgnored, nextDefaults.includeIgnored)
        if (patchA.browseMode !== undefined) assert.equal(afterA.browseMode, patchA.browseMode)
        else assert.equal(afterA.browseMode, nextDefaults.browseMode)
        if (patchA.gitMode !== undefined) assert.equal(afterA.gitMode, patchA.gitMode)
        else assert.equal(afterA.gitMode, nextDefaults.gitMode)
        if (patchA.diffLayout !== undefined) assert.equal(afterA.diffLayout, patchA.diffLayout)
        else assert.equal(afterA.diffLayout, nextDefaults.diffLayout)
        if (patchA.wordWrap !== undefined) assert.equal(afterA.wordWrap, patchA.wordWrap)
        else assert.equal(afterA.wordWrap, nextDefaults.wordWrap)

        // 重置 idA 的覆盖后，idA 立刻与 nextDefaults 一致
        const resetA = resolveSpacePreferences(resetSpaceOverrides(prefs, idA), idA)
        assert.equal(resetA.includeIgnored, nextDefaults.includeIgnored)
        assert.equal(resetA.browseMode, nextDefaults.browseMode)
        assert.equal(resetA.gitMode, nextDefaults.gitMode)
        assert.equal(resetA.diffLayout, nextDefaults.diffLayout)
        assert.equal(resetA.wordWrap, nextDefaults.wordWrap)
        assert.equal(resetA.hasOverrides, false)
      },
    ),
    { numRuns: 200 },
  )
})

void test('属性：resetAllSpaceOverrides 清零覆盖计数，clearAllSpaceMemories 清空全仓记忆且保留全局默认', () => {
  fc.assert(
    fc.property(
      defaultsArb,
      fc.array(fc.tuple(spaceIdArb, spacePatchArb), { maxLength: 20 }),
      (defaults, ops) => {
        let prefs = updateGlobalDefaults(defaultBrowsePreferences(), defaults)
        for (let i = 0; i < ops.length; i += 1) {
          const [id, patch] = ops[i]
          prefs = updateSpaceMemory(prefs, id, patch, `2026-12-31T12:00:${String(i % 60).padStart(2, '0')}Z`)
        }
        const afterResetAll = resetAllSpaceOverrides(prefs)
        assert.equal(countSpacesWithOverrides(afterResetAll), 0)
        assert.deepEqual(afterResetAll.defaults, defaults)

        const afterClear = clearAllSpaceMemories(prefs)
        assert.equal(countRememberedSpaces(afterClear), 0)
        assert.deepEqual(afterClear.defaults, defaults)
      },
    ),
    { numRuns: 150 },
  )
})
