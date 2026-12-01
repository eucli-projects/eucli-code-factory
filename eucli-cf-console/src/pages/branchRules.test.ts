import assert from 'node:assert/strict'
import test from 'node:test'
import type { PullRequest, PullRequestStatus } from '../api/types.ts'
import { formatPorts, openPROf } from './branchRules.ts'

function pr(id: string, branch: string, status: PullRequestStatus): PullRequest {
  return {
    id,
    branch,
    commit: 'c1',
    title: '标题',
    description: '描述',
    status,
    createdAt: '2026-11-19T09:00:00Z',
    updatedAt: '2026-11-19T09:00:00Z',
    branchExists: true,
    headMatchesPR: true,
  }
}

test('openPROf 只命中该分支处于 open 的 PR', () => {
  const prs = [pr('pr-001', '001-a/x', 'merged'), pr('pr-002', '001-a/x', 'open'), pr('pr-003', '002-b/y', 'open')]

  assert.equal(openPROf(prs, '001-a/x')?.id, 'pr-002')
  assert.equal(openPROf(prs, '002-b/y')?.id, 'pr-003')
  assert.equal(openPROf(prs, '003-c/z'), undefined)
})

test('openPROf 对非 open 状态的 PR 返回 undefined', () => {
  assert.equal(openPROf([pr('pr-001', '001-a/x', 'closed')], '001-a/x'), undefined)
  assert.equal(openPROf([pr('pr-001', '001-a/x', 'merged')], '001-a/x'), undefined)
  assert.equal(openPROf([], '001-a/x'), undefined)
})

test('formatPorts 按给定顺序拼出端口文本', () => {
  assert.equal(formatPorts([{ name: 'api', port: 20000 }, { name: 'web', port: 20001 }]), 'api 20000 · web 20001')
  assert.equal(formatPorts([]), '')
})
