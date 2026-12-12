import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import type { PortAssignment, PullRequest, PullRequestStatus } from '../api/types.ts'
import { formatPorts, openPROf } from './branchRules.ts'

const SEED = 20261212
const OPTIONS = { seed: SEED, numRuns: 200 }

const portAssignment = (): fc.Arbitrary<PortAssignment> =>
  fc.record({
    name: fc.string(),
    port: fc.integer({ min: 0, max: 70000 }),
  })

const status = fc.constantFrom<PullRequestStatus>('open', 'merged', 'closed')

const pullRequest = (): fc.Arbitrary<PullRequest> =>
  fc.record({
    id: fc.string(),
    branch: fc.string(),
    commit: fc.string(),
    title: fc.string(),
    description: fc.string(),
    status,
    createdAt: fc.constant('2026-12-12T00:00:00Z'),
    updatedAt: fc.constant('2026-12-12T00:00:00Z'),
    branchExists: fc.boolean(),
    headMatchesPR: fc.boolean(),
  })

test('formatPorts 按顺序拼出「名字 端口」并用分隔符连接', () => {
  fc.assert(
    fc.property(fc.array(portAssignment()), ports => {
      const expected = ports.map(item => `${item.name} ${item.port}`).join(' · ')
      if (formatPorts(ports) !== expected) return false
      if (ports.length === 0) return formatPorts(ports) === ''
      return formatPorts(ports).split(' · ').length === ports.length
    }),
    OPTIONS,
  )
})

test('openPROf 只返回该分支第一条 open 的 PR', () => {
  fc.assert(
    fc.property(fc.array(pullRequest()), fc.string(), (prs, branch) => {
      const expected = prs.find(pr => pr.branch === branch && pr.status === 'open')
      const actual = openPROf(prs, branch)
      if (actual !== expected) return false
      return actual === undefined || (actual.branch === branch && actual.status === 'open')
    }),
    OPTIONS,
  )
})

test('openPROf 对没有 open PR 的分支返回 undefined', () => {
  fc.assert(
    fc.property(
      fc.array(pullRequest()),
      fc.string(),
      fc.constantFrom<PullRequestStatus>('merged', 'closed'),
      (prs, branch, closedStatus) => {
        const withoutOpen = prs.map(pr => (pr.branch === branch ? { ...pr, status: closedStatus } : pr))
        return openPROf(withoutOpen, branch) === undefined
      },
    ),
    OPTIONS,
  )
  assert.equal(openPROf([], '001-a/x'), undefined)
})
