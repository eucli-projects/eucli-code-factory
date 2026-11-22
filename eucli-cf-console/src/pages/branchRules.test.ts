import assert from 'node:assert/strict'
import test from 'node:test'
import type { BranchStatus, Job, QueueStatus, VerifyInfo } from '../api/types.ts'
import { busyJob, canEnqueue, lastRejection, queueEntry } from './branchRules.ts'

function job(id: string, kind: Job['kind'], target: string): Job {
  return { id, kind, target, state: 'running', created: '2026-11-19T09:00:00Z' }
}

function branch(name: string, lastVerify?: VerifyInfo): BranchStatus {
  return {
    name,
    slot: 1,
    suffix: '001-x',
    portBase: 5100,
    worktree: 'E:/s/wt',
    lastVerify,
  }
}

function queue(items: QueueStatus['items'] = [], rejections: QueueStatus['rejections'] = []): QueueStatus {
  return { main: 'abc1234', items, rounds: [], rejections }
}

test('busyJob 命中同一分支的分支类作业', () => {
  const jobs = [job('j-1', 'verify', '001-a/x'), job('j-2', 'open', '001-a/y')]
  assert.equal(busyJob(jobs, '001-a/x')?.id, 'j-1')
  assert.equal(busyJob(jobs, '001-a/y')?.id, 'j-2')
})

test('busyJob 对目标不同的作业返回 undefined', () => {
  assert.equal(busyJob([job('j-1', 'verify', '001-a/x')], '001-a/y'), undefined)
})

test('busyJob 不把 round 作业算作分支忙碌', () => {
  assert.equal(busyJob([job('j-1', 'round', '001-a/x')], '001-a/x'), undefined)
})

test('queueEntry 位置从 1 起', () => {
  const q = queue([
    { branch: '001-a/x', commit: 'c1', time: '2026-11-19T09:00:00Z' },
    { branch: '002-b/y', commit: 'c2', time: '2026-11-19T09:01:00Z', priority: true },
  ])
  const first = queueEntry(q, '001-a/x')
  assert.equal(first?.position, 1)
  assert.equal(first?.item.commit, 'c1')
  const second = queueEntry(q, '002-b/y')
  assert.equal(second?.position, 2)
  assert.equal(second?.item.priority, true)
})

test('queueEntry 不在队列时返回 undefined', () => {
  assert.equal(queueEntry(queue(), '001-a/x'), undefined)
  assert.equal(queueEntry(queue([{ branch: '001-a/x', commit: 'c1', time: 't' }]), '002-b/y'), undefined)
})

test('lastRejection 返回该分支最近一次退回结果', () => {
  const q = queue([], [
    { branch: '001-a/x', round: 3, time: 't1', reason: '叠加冲突', conflict: true },
    { branch: '002-b/y', round: 4, time: 't2', reason: '单独测试失败' },
  ])
  assert.equal(lastRejection(q, '001-a/x')?.reason, '叠加冲突')
  assert.equal(lastRejection(q, '002-b/y')?.conflict, undefined)
  assert.equal(lastRejection(q, '003-c/z'), undefined)
})

test('canEnqueue 只在不忙、不在队列且最近自测通过时为真', () => {
  const passed = branch('001-a/x', { commit: 'c1', result: 'passed', time: 't' })
  const failed = branch('001-a/x', { commit: 'c1', result: 'failed', time: 't', reason: 'x' })

  assert.equal(canEnqueue(passed, undefined, false), true)
  // 忙
  assert.equal(canEnqueue(passed, job('j-1', 'verify', '001-a/x'), false), false)
  // 已在队列
  assert.equal(canEnqueue(passed, undefined, true), false)
  // 最近自测失败
  assert.equal(canEnqueue(failed, undefined, false), false)
  // 未自测
  assert.equal(canEnqueue(branch('001-a/x'), undefined, false), false)
})
