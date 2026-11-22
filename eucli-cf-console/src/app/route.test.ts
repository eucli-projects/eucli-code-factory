import assert from 'node:assert/strict'
import test from 'node:test'
import { routeForCommand } from './route.ts'

test('routeForCommand 把三个命令映射到页面', () => {
  assert.deepEqual(routeForCommand('open-console'), { page: 'overview' })
  assert.deepEqual(routeForCommand('open-jobs'), { page: 'jobs' })
  assert.deepEqual(routeForCommand('open-connection'), { page: 'connection' })
})

test('routeForCommand 对未知命令与空命令返回 undefined', () => {
  assert.equal(routeForCommand('nope'), undefined)
  assert.equal(routeForCommand(''), undefined)
})
