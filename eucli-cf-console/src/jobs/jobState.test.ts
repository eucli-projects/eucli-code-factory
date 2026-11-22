import assert from 'node:assert/strict'
import test from 'node:test'
import type { Job } from '../api/types.ts'
import { isDone, prune, update, upsert } from './jobState.ts'

function job(id: string, overrides: Partial<Job> = {}): Job {
  return {
    id,
    kind: 'verify',
    state: 'running',
    created: '2026-11-19T09:00:00Z',
    ...overrides,
  } as Job
}

test('isDone 只有成功与失败算结束', () => {
  assert.equal(isDone(job('j-1', { state: 'succeeded' })), true)
  assert.equal(isDone(job('j-2', { state: 'failed' })), true)
  assert.equal(isDone(job('j-3', { state: 'queued' })), false)
  assert.equal(isDone(job('j-4', { state: 'running' })), false)
})

test('upsert 新增时追加并记录 label 与时间', () => {
  const next = upsert([], job('j-1'), '自测 001-a/x', 1000)
  assert.equal(next.length, 1)
  assert.equal(next[0].job.id, 'j-1')
  assert.equal(next[0].label, '自测 001-a/x')
  assert.equal(next[0].addedAt, 1000)
})

test('upsert 替换同 id 的 job 并保留 label 与 addedAt', () => {
  const first = upsert([], job('j-1'), '自测 001-a/x', 1000)
  const next = upsert(first, job('j-1', { state: 'succeeded' }), '另一个标签', 2000)
  assert.equal(next.length, 1)
  assert.equal(next[0].job.state, 'succeeded')
  assert.equal(next[0].label, '自测 001-a/x')
  assert.equal(next[0].addedAt, 1000)
})

test('update 只替换同 id 的 job', () => {
  const list = upsert(upsert([], job('j-1'), 'a', 1000), job('j-2'), 'b', 1000)
  const next = update(list, job('j-2', { state: 'failed' }))
  assert.equal(next.length, 2)
  assert.equal(next[0].job.id, 'j-1')
  assert.equal(next[0].label, 'a')
  assert.equal(next[1].job.state, 'failed')
  assert.equal(next[1].label, 'b')
  assert.equal(next[1].addedAt, 1000)

  assert.equal(update(list, job('j-9')).length, 2)
})

test('prune 保留未结束、保留新结束、移除旧结束', () => {
  const now = 1_000_000
  const keepMs = 60_000
  const list = [
    { job: job('j-run', { state: 'running' }), label: '运行中', addedAt: 0 },
    { job: job('j-new', { state: 'succeeded', finished: new Date(now - 10_000).toISOString() }), label: '新结束', addedAt: 0 },
    { job: job('j-old', { state: 'failed', finished: new Date(now - 90_000).toISOString() }), label: '旧结束', addedAt: 0 },
  ]
  const next = prune(list, now, keepMs)
  assert.deepEqual(next.map(item => item.job.id), ['j-run', 'j-new'])
})

test('prune 缺 finished 时按 addedAt 判断', () => {
  const now = 1_000_000
  const keepMs = 60_000
  const list = [
    { job: job('j-fresh', { state: 'succeeded' }), label: '刚结束', addedAt: now - 5_000 },
    { job: job('j-stale', { state: 'failed' }), label: '早结束', addedAt: now - 120_000 },
  ]
  assert.deepEqual(prune(list, now, keepMs).map(item => item.job.id), ['j-fresh'])
})
