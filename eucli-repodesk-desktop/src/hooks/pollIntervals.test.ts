import assert from 'node:assert/strict'
import test from 'node:test'
import { POLL } from './pollIntervals.ts'

void test('POLL 区分总览低频与单仓内实时刷新频率', () => {
  assert.ok(POLL.overview >= 30_000, `总览页轮询必须保持低频（>=30s），实际 ${POLL.overview}ms`)
  assert.ok(POLL.space <= 3_000, `单仓内状态必须保持正常实时频率（<=3s），实际 ${POLL.space}ms`)
  assert.ok(POLL.gitStatus <= 3_000, `单仓内 Git 未提交改动必须保持正常实时频率（<=3s），实际 ${POLL.gitStatus}ms`)
})
