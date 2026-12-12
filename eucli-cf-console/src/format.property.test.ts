import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import type { FeedbackKind, FeedbackStatus, PullRequestStatus } from './api/types.ts'
import {
  feedbackKindLabel,
  feedbackStatusLabel,
  formatTime,
  prStatusLabel,
  prStatusTone,
  shortCommit,
  spaceName,
} from './format.ts'

// 固定种子：同一份代码任何一次运行都看同一批随机语料。
const SEED = 20261212
const OPTIONS = { seed: SEED, numRuns: 200 }

test('formatTime 与本地时间分量一致', () => {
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

test('formatTime 对任意字符串只会给出格式化时间或破折号', () => {
  fc.assert(
    fc.property(fc.string(), iso => {
      const formatted = formatTime(iso)
      if (Number.isNaN(new Date(iso).getTime())) return formatted === '—'
      return /^\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(formatted)
    }),
    OPTIONS,
  )
})

test('shortCommit 取去空白后的前 7 位', () => {
  fc.assert(
    fc.property(fc.string(), sha => {
      const trimmed = sha.trim()
      const expected = trimmed === '' ? '—' : trimmed.slice(0, 7)
      return shortCommit(sha) === expected
    }),
    OPTIONS,
  )
})

test('shortCommit 对任意输入长度不超过 7 或为破折号', () => {
  fc.assert(
    fc.property(fc.string(), sha => {
      const value = shortCommit(sha)
      return value === '—' || value.length <= 7
    }),
    OPTIONS,
  )
})

test('spaceName 取路径最后一段且不残留分隔符', () => {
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

test('标签函数对已知取值与任意字符串都有确定结果', () => {
  const kinds = ['pain', 'bug', 'idea', 'doc'] as const
  const statuses = ['open', 'resolved', 'dismissed'] as const
  const prStatuses = ['open', 'merged', 'closed'] as const
  for (const kind of kinds) assert.notEqual(feedbackKindLabel(kind), '')
  for (const status of statuses) assert.notEqual(feedbackStatusLabel(status), '')
  for (const status of prStatuses) assert.notEqual(prStatusLabel(status), '')
  for (const status of prStatuses) assert.ok(['warn', 'ok', 'neutral'].includes(prStatusTone(status)))

  const kindLabels: Record<FeedbackKind, string> = { pain: '卡手', bug: '缺陷', idea: '想法', doc: '文档' }
  fc.assert(
    fc.property(fc.constantFrom(...kinds, 'nope', ''), raw => feedbackKindLabel(raw as FeedbackKind) === (kindLabels[raw as FeedbackKind] ?? raw)),
    OPTIONS,
  )

  const statusLabels: Record<FeedbackStatus, string> = { open: '待处理', resolved: '已解决', dismissed: '已驳回' }
  fc.assert(
    fc.property(fc.constantFrom(...statuses, 'nope', ''), raw => feedbackStatusLabel(raw as FeedbackStatus) === (statusLabels[raw as FeedbackStatus] ?? raw)),
    OPTIONS,
  )

  const prLabels: Record<PullRequestStatus, string> = { open: '待处理', merged: '已合并', closed: '已关闭' }
  fc.assert(
    fc.property(fc.constantFrom(...prStatuses, 'nope', ''), raw => prStatusLabel(raw as PullRequestStatus) === (prLabels[raw as PullRequestStatus] ?? raw)),
    OPTIONS,
  )

  fc.assert(
    fc.property(
      fc.constantFrom(...prStatuses, 'nope', ''),
      raw => prStatusTone(raw as PullRequestStatus) === (raw === 'open' ? 'warn' : raw === 'merged' ? 'ok' : 'neutral'),
    ),
    OPTIONS,
  )
})
