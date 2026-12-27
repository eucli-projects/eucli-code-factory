import assert from 'node:assert/strict'
import test from 'node:test'

import { parseArgs } from './run.mjs'

test('verify-console-light: parseArgs handles defaults, --skip-build, --help, and rejects unknown args', () => {
  assert.deepEqual(parseArgs([]), { help: false, skipBuild: false })
  assert.deepEqual(parseArgs(['--skip-build']), { help: false, skipBuild: true })
  assert.deepEqual(parseArgs(['-h']), { help: true, skipBuild: false })
  assert.throws(() => parseArgs(['--bad']), /未知参数/)
})
