import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import { routeForCommand } from './route.ts'

const SEED = 20261212
const OPTIONS = { seed: SEED, numRuns: 200 }

const padding = fc
  .array(fc.constantFrom(' ', '\t', '\n', '\r'), { maxLength: 4 })
  .map(parts => parts.join(''))

void test('routeForCommand 只认识两个命令，且忽略首尾空白', () => {
  fc.assert(
    fc.property(fc.string(), command => {
      const route = routeForCommand(command)
      const trimmed = command.trim()
      if (trimmed === 'open-console') return route?.page === 'overview'
      if (trimmed === 'open-connection') return route?.page === 'connection'
      return route === undefined
    }),
    OPTIONS,
  )
})

void test('两个命令加上任意空白仍然映射到同一页面', () => {
  const commands = ['open-console', 'open-connection'] as const
  fc.assert(
    fc.property(fc.constantFrom(...commands), padding, padding, (command, before, after) => {
      const route = routeForCommand(`${before}${command}${after}`)
      return route?.page === (command === 'open-console' ? 'overview' : 'connection')
    }),
    OPTIONS,
  )
  assert.deepEqual(routeForCommand('open-console'), { page: 'overview' })
  assert.deepEqual(routeForCommand('open-connection'), { page: 'connection' })
})
