import assert from 'node:assert/strict'
import test from 'node:test'

import { parseArgs } from './run.mjs'

test('verify-console-property: parseArgs handles defaults, seed/steps bounds, and rejects invalid args', () => {
  assert.deepEqual(parseArgs([]), { help: false, seed: 20261212, steps: 30, skipBuild: false })
  assert.deepEqual(parseArgs(['--seed', '42', '--steps=15', '--skip-build']), {
    help: false,
    seed: 42,
    steps: 15,
    skipBuild: true,
  })
  assert.deepEqual(parseArgs(['--help']), { help: true, seed: 20261212, steps: 30, skipBuild: false })
  assert.throws(() => parseArgs(['--seed', 'abc']), /非负整数/)
  assert.throws(() => parseArgs(['--steps', '0']), /1～500/)
  assert.throws(() => parseArgs(['--unknown']), /未知参数/)
})
