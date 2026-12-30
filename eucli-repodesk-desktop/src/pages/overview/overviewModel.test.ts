import assert from 'node:assert/strict'
import test from 'node:test'
import type { Registration } from '../../api/types.ts'
import {
  DEFAULT_OVERVIEW_PREFS,
  canDragReorder,
  computeReorderedIds,
  filterAndSortSpaces,
  parseOverviewPrefs,
  serializeOverviewPrefs,
  shouldSuppressClickAfterDrag,
} from './overviewModel.ts'

const SPACES: Registration[] = [
  { id: 's1', root: 'E:\\proj\\zeta-repo', kind: 'repo', modifiedAt: 1700000002000 },
  { id: 's2', root: 'E:\\proj\\alpha-workspace', kind: 'multi-repo', repoCount: 2, modifiedAt: 1700000005000 },
  { id: 's3', root: 'E:\\work\\beta-2', kind: 'repo', modifiedAt: 1700000001000 },
  { id: 's4', root: 'E:\\work\\beta-10', kind: 'repo' },
]

void test('filterAndSortSpaces 按名称或路径忽略大小写过滤', () => {
  assert.deepEqual(
    filterAndSortSpaces(SPACES, '  ALPHA ', 'custom', 'asc').map(item => item.id),
    ['s2'],
  )
  assert.deepEqual(
    filterAndSortSpaces(SPACES, 'e:\\work', 'custom', 'asc').map(item => item.id),
    ['s3', 's4'],
  )
  assert.deepEqual(
    filterAndSortSpaces(SPACES, 'not-found', 'custom', 'asc'),
    [],
  )
})

void test('filterAndSortSpaces 自定义排序支持正序与倒序正交切换', () => {
  assert.deepEqual(
    filterAndSortSpaces(SPACES, '', 'custom', 'asc').map(item => item.id),
    ['s1', 's2', 's3', 's4'],
  )
  assert.deepEqual(
    filterAndSortSpaces(SPACES, '', 'custom', 'desc').map(item => item.id),
    ['s4', 's3', 's2', 's1'],
  )
})

void test('filterAndSortSpaces 按名称自然排序并支持正倒序', () => {
  assert.deepEqual(
    filterAndSortSpaces(SPACES, '', 'name', 'asc').map(item => item.id),
    ['s2', 's3', 's4', 's1'],
  )
  assert.deepEqual(
    filterAndSortSpaces(SPACES, '', 'name', 'desc').map(item => item.id),
    ['s1', 's4', 's3', 's2'],
  )
})

void test('filterAndSortSpaces 按修改日期正倒序排序且缺失时间戳始终垫底', () => {
  assert.deepEqual(
    filterAndSortSpaces(SPACES, '', 'modified', 'asc').map(item => item.id),
    ['s3', 's1', 's2', 's4'],
  )
  assert.deepEqual(
    filterAndSortSpaces(SPACES, '', 'modified', 'desc').map(item => item.id),
    ['s2', 's1', 's3', 's4'],
  )
})

void test('canDragReorder 仅在自定义排序且未输入搜索词时允许拖拽', () => {
  assert.equal(canDragReorder('', 'custom'), true)
  assert.equal(canDragReorder('   ', 'custom'), true)
  assert.equal(canDragReorder('alpha', 'custom'), false)
  assert.equal(canDragReorder('', 'name'), false)
  assert.equal(canDragReorder('', 'modified'), false)
})

void test('computeReorderedIds 支持正序与倒序视图下的拖拽重排并折算回服务端顺序', () => {
  assert.deepEqual(computeReorderedIds(['s1', 's2', 's3'], 's3', 's1', 'asc'), ['s3', 's1', 's2'])
  assert.deepEqual(computeReorderedIds(['s3', 's2', 's1'], 's1', 's3', 'desc'), ['s2', 's3', 's1'])
  assert.equal(computeReorderedIds(['s1', 's2'], 's1', 's1', 'asc'), null)
  assert.equal(computeReorderedIds(['s1', 's2'], 's1', 'missing', 'asc'), null)
})

void test('parseOverviewPrefs 兼容缺失、损坏与部分非法字段并保持正常往返', () => {
  assert.deepEqual(parseOverviewPrefs(null), DEFAULT_OVERVIEW_PREFS)
  assert.deepEqual(parseOverviewPrefs('{broken'), DEFAULT_OVERVIEW_PREFS)
  assert.deepEqual(
    parseOverviewPrefs(JSON.stringify({ viewMode: 'list', sortBy: 'weird', sortOrder: 'desc' })),
    { viewMode: 'list', sortBy: 'custom', sortOrder: 'desc' },
  )
  const sample = { viewMode: 'list' as const, sortBy: 'modified' as const, sortOrder: 'desc' as const }
  assert.deepEqual(parseOverviewPrefs(serializeOverviewPrefs(sample)), sample)
})

void test('shouldSuppressClickAfterDrag 屏蔽拖拽结束瞬间残留的误点击并放行正常点击', () => {
  assert.equal(shouldSuppressClickAfterDrag(1000, 0), false)
  assert.equal(shouldSuppressClickAfterDrag(1100, 1000), true)
  assert.equal(shouldSuppressClickAfterDrag(1249, 1000), true)
  assert.equal(shouldSuppressClickAfterDrag(1250, 1000), false)
  assert.equal(shouldSuppressClickAfterDrag(2000, 1000), false)
})
