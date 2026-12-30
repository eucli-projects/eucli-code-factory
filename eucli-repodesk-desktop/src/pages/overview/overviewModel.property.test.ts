import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import type { Registration } from '../../api/types.ts'
import {
  type OverviewPrefs,
  type OverviewSortBy,
  type OverviewSortOrder,
  type OverviewViewMode,
  computeReorderedIds,
  filterAndSortSpaces,
  parseOverviewPrefs,
  serializeOverviewPrefs,
} from './overviewModel.ts'

const viewModeArb = fc.constantFrom<OverviewViewMode>('card', 'list')
const sortByArb = fc.constantFrom<OverviewSortBy>('custom', 'modified', 'name')
const sortOrderArb = fc.constantFrom<OverviewSortOrder>('asc', 'desc')

const spacesArb = fc
  .uniqueArray(fc.integer({ min: 1, max: 500 }), { minLength: 0, maxLength: 20 })
  .chain(nums =>
    fc.tuple(
      ...nums.map(n =>
        fc.record({
          id: fc.constant(`space-${n}`),
          root: fc.stringMatching(/^[a-zA-Z0-9_-]{1,12}$/).map(name => `E:\\repos\\${name}-${n}`),
          kind: fc.constantFrom<'multi-repo' | 'repo' | 'folder'>('multi-repo', 'repo', 'folder'),
          modifiedAt: fc.option(fc.integer({ min: 1_000_000, max: 2_000_000_000_000 }), { nil: undefined }),
        }),
      ),
    ),
  )

void test('overviewModel: parseOverviewPrefs 与 serializeOverviewPrefs 无损往返', () => {
  fc.assert(
    fc.property(viewModeArb, sortByArb, sortOrderArb, (viewMode, sortBy, sortOrder) => {
      const prefs: OverviewPrefs = { viewMode, sortBy, sortOrder }
      assert.deepEqual(parseOverviewPrefs(serializeOverviewPrefs(prefs)), prefs)
    }),
    { seed: 20261229, numRuns: 100 },
  )
})

void test('overviewModel: filterAndSortSpaces 永不修改原数组且自定义倒序严格为正序反转', () => {
  fc.assert(
    fc.property(spacesArb, fc.string({ maxLength: 8 }), sortByArb, sortOrderArb, (spaces, query, sortBy, sortOrder) => {
      const snapshot = spaces.map(item => item.id)
      const result = filterAndSortSpaces(spaces, query, sortBy, sortOrder)
      assert.deepEqual(spaces.map(item => item.id), snapshot)
      assert.ok(result.length <= spaces.length)

      const asc = filterAndSortSpaces(spaces, query, 'custom', 'asc').map(item => item.id)
      const desc = filterAndSortSpaces(spaces, query, 'custom', 'desc').map(item => item.id)
      assert.deepEqual(desc, [...asc].reverse())
    }),
    { seed: 20261230, numRuns: 100 },
  )
})

void test('overviewModel: computeReorderedIds 保持集合不变并在原排序方向下将拖拽项落到目标槽位', () => {
  fc.assert(
    fc.property(
      spacesArb.filter(list => list.length >= 2),
      sortOrderArb,
      fc.nat(),
      fc.nat(),
      (spaces, sortOrder, rawFrom, rawTo) => {
        const visible = filterAndSortSpaces(spaces, '', 'custom', sortOrder)
        const fromIdx = rawFrom % visible.length
        const toIdx = rawTo % visible.length
        const fromId = visible[fromIdx].id
        const toId = visible[toIdx].id
        const nextServerIds = computeReorderedIds(
          visible.map(item => item.id),
          fromId,
          toId,
          sortOrder,
        )
        if (fromId === toId) {
          assert.equal(nextServerIds, null)
          return
        }
        assert.ok(nextServerIds !== null)
        assert.deepEqual([...nextServerIds].sort(), spaces.map(item => item.id).sort())
        const byId = new Map<string, Registration>(spaces.map(item => [item.id, item]))
        const reorderedSpaces = nextServerIds.map(id => byId.get(id)!)
        const nextVisible = filterAndSortSpaces(reorderedSpaces, '', 'custom', sortOrder)
        assert.equal(nextVisible[toIdx].id, fromId)
      },
    ),
    { seed: 20261231, numRuns: 100 },
  )
})
