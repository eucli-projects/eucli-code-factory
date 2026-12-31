import assert from 'node:assert/strict'
import test from 'node:test'
import type { GitTarget } from '../../../api/types.ts'
import { buildGitTargetSelectOptions } from './gitTargetOptions.ts'

void test('buildGitTargetSelectOptions 为不同形态分支生成结构化标签与徽标', () => {
  const targets: GitTarget[] = [
    { name: 'main', main: true, checkedOut: true, worktree: '/repo', head: 'abc1234' },
    { name: 'feat/ui', main: false, checkedOut: true, worktree: '/wt/feat', head: 'def5678' },
    { name: 'archive/old', main: false, checkedOut: false, head: '1112223' },
    { name: 'HEAD', main: false, checkedOut: true, detached: true, worktree: '/wt/d', head: '9998887' },
    { name: 'broken', main: false, checkedOut: false, problem: '损坏的引用' },
  ]

  const options = buildGitTargetSelectOptions(targets)
  assert.deepEqual(
    options.map(item => ({
      value: item.value,
      label: item.label,
      badges: item.badges,
    })),
    [
      { value: 'main', label: 'main', badges: [{ text: '主分支', tone: 'accent' }] },
      { value: 'feat/ui', label: 'feat/ui', badges: [] },
      { value: 'archive/old', label: 'archive/old', badges: [{ text: '仅分支', tone: 'neutral' }] },
      { value: 'HEAD', label: 'HEAD', badges: [{ text: '分离头指针', tone: 'warn' }] },
      {
        value: 'broken',
        label: 'broken',
        badges: [
          { text: '仅分支', tone: 'neutral' },
          { text: '不可查看', tone: 'danger' },
        ],
      },
    ],
  )
})
