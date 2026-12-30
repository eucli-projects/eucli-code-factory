import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import type { SpaceKind } from './api/types.ts'
import { formatTime, shortCommit, spaceKindLabel, spaceName } from './format.ts'

// 固定种子：同一份代码任何一次运行都看同一批随机语料。
const SEED = 20261212
const OPTIONS = { seed: SEED, numRuns: 200 }

void test('formatTime 与本地时间分量一致', () => {
  fc.assert(
    fc.property(fc.integer({ min: 946684800000, max: 1893456000000 }), timestamp => {
      const date = new Date(timestamp)
      const pad = (value: number) => String(value).padStart(2, '0')
      const expected = `${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
      return formatTime(date.toISOString()) === expected
    }),
    OPTIONS,
  )
})

void test('formatTime 对任意字符串只会给出格式化时间或破折号', () => {
  fc.assert(
    fc.property(fc.string(), iso => {
      const formatted = formatTime(iso)
      if (Number.isNaN(new Date(iso).getTime())) return formatted === '—'
      return /^\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(formatted)
    }),
    OPTIONS,
  )
})

void test('shortCommit 取去空白后的前 7 位', () => {
  fc.assert(
    fc.property(fc.string(), sha => {
      const trimmed = sha.trim()
      const expected = trimmed === '' ? '—' : trimmed.slice(0, 7)
      return shortCommit(sha) === expected
    }),
    OPTIONS,
  )
})

void test('shortCommit 对任意输入长度不超过 7 或为破折号', () => {
  fc.assert(
    fc.property(fc.string(), sha => {
      const value = shortCommit(sha)
      return value === '—' || value.length <= 7
    }),
    OPTIONS,
  )
})

void test('spaceName 取路径最后一段且不残留分隔符', () => {
  fc.assert(
    fc.property(fc.string(), root => {
      const parts = root.split(/[\\/]+/).filter(part => part !== '')
      const actual = spaceName(root)
      if (parts.length === 0) return actual === root
      return actual === parts[parts.length - 1] && !/[\\/]/.test(actual)
    }),
    OPTIONS,
  )
})

void test('spaceKindLabel 对已知形态与任意字符串都有确定结果', () => {
  const kinds = ['multi-repo', 'repo', 'folder'] as const
  const labels: Record<SpaceKind, string> = { 'multi-repo': '多仓库目录', repo: 'Git 仓库', folder: '文件夹' }
  for (const kind of kinds) assert.notEqual(spaceKindLabel(kind), '')

  fc.assert(
    fc.property(
      fc.constantFrom(...kinds, 'nope', ''),
      raw => spaceKindLabel((raw || undefined) as SpaceKind | undefined) === (raw ? (labels[raw as SpaceKind] ?? raw) : '未探测'),
    ),
    OPTIONS,
  )
})
