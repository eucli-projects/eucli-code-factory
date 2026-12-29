import assert from 'node:assert/strict'
import test from 'node:test'
import { DEFAULT_SPACE_TAB, routeForCommand, SPACE_TABS } from './route.ts'

void test('routeForCommand 把两个命令映射到页面', () => {
  assert.deepEqual(routeForCommand('open-console'), { page: 'overview' })
  assert.deepEqual(routeForCommand('open-connection'), { page: 'connection' })
})

void test('routeForCommand 对未知命令与空命令返回 undefined', () => {
  assert.equal(routeForCommand('nope'), undefined)
  assert.equal(routeForCommand('open-jobs'), undefined)
  assert.equal(routeForCommand(''), undefined)
})

void test('SPACE_TABS 按文件、Git、分支顺序排列且默认停在文件', () => {
  assert.deepEqual([...SPACE_TABS], ['files', 'git', 'branches'])
  assert.equal(DEFAULT_SPACE_TAB, 'files')
})
