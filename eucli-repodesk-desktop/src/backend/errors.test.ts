import assert from 'node:assert/strict'
import test from 'node:test'
import type { ErrorCode } from './errors.ts'
import { BackendError, explainError, toBackendError } from './errors.ts'

void test('toBackendError 对 BackendError 原样返回', () => {
  const original = new BackendError('unauthorized', 'Key 不正确')
  assert.equal(toBackendError(original), original)
})

void test('toBackendError 把普通 Error 与字符串转为 transport', () => {
  const fromError = toBackendError(new Error('后台连接已关闭'))
  assert.equal(fromError.code, 'transport')
  assert.equal(fromError.message, '后台连接已关闭')

  const fromString = toBackendError('boom')
  assert.equal(fromString.code, 'transport')
  assert.equal(fromString.message, 'boom')

  assert.equal(toBackendError(undefined).code, 'transport')
})

void test('explainError 的八种 code 标题', () => {
  const titles: Record<ErrorCode, string> = {
    'not-configured': '还没有配置服务器连接',
    unreachable: '连不上 eucli-rdd',
    unauthorized: 'Key 不正确',
    'server-error': '服务器拒绝了请求',
    'bad-params': '请求参数不正确',
    'unknown-method': '控制台后台不认识这个请求',
    internal: '控制台后台内部错误',
    transport: '和控制台后台的连接出了问题',
  }
  for (const [code, title] of Object.entries(titles) as [ErrorCode, string][]) {
    assert.equal(explainError(new BackendError(code, '原文')).title, title, code)
  }
})

void test('explainError 给 unreachable 与 unauthorized 追加说明', () => {
  const unreachable = explainError(new BackendError('unreachable', '连不上'))
  assert.equal(
    unreachable.detail,
    '连不上\n请确认目标 eucli-rdd 服务器已启动并检查地址与端口，或切换回内置服务器。',
  )

  const unauthorized = explainError(new BackendError('unauthorized', 'Key 不正确'))
  assert.equal(
    unauthorized.detail,
    'Key 不正确\n请核对目标 eucli-rdd 的访问 Key，并在连接设置中重新保存。',
  )
})

void test('explainError 其余说明就是原文', () => {
  assert.equal(explainError(new BackendError('server-error', '分支不存在')).detail, '分支不存在')
  assert.equal(explainError(new BackendError('transport', '后台连接超时')).detail, '后台连接超时')
})
