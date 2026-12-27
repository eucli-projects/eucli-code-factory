import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import type { ErrorCode } from './errors.ts'
import { BackendError, explainError, isErrorCode, toBackendError } from './errors.ts'

const SEED = 20261212
const OPTIONS = { seed: SEED, numRuns: 200 }

const CODES: readonly ErrorCode[] = [
  'bad-params',
  'unknown-method',
  'not-configured',
  'unreachable',
  'unauthorized',
  'server-error',
  'internal',
  'transport',
]

void test('toBackendError 永远返回 BackendError，非 BackendError 一律归为 transport', () => {
  fc.assert(
    fc.property(fc.anything(), value => {
      const converted = toBackendError(value)
      if (!(converted instanceof BackendError)) return false
      if (value instanceof BackendError) return converted === value
      if (converted.code !== 'transport') return false
      const expected = value instanceof Error ? value.message : String(value ?? '')
      return converted.message === (expected || '后台请求失败')
    }),
    OPTIONS,
  )
})

void test('isErrorCode 只认识协议定义的八个错误码', () => {
  for (const code of CODES) assert.equal(isErrorCode(code), true, code)
  fc.assert(
    fc.property(fc.string(), value => isErrorCode(value) === (CODES as readonly string[]).includes(value)),
    OPTIONS,
  )
})

void test('explainError 对每个错误码都有非空标题并保留原文', () => {
  fc.assert(
    fc.property(fc.constantFrom(...CODES), fc.string(), (code, message) => {
      const explained = explainError(new BackendError(code, message))
      if (explained.title === '') return false
      if (!explained.detail.includes(message)) return false
      if (code === 'unreachable') return explained.detail.includes('请确认目标 eucli-cfd 服务器已启动')
      if (code === 'unauthorized') return explained.detail.includes('在连接设置中重新保存')
      return true
    }),
    OPTIONS,
  )
})
