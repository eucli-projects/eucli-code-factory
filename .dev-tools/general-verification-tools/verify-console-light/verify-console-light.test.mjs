import assert from 'node:assert/strict'
import test from 'node:test'

import { parseArgs } from './run.mjs'

test('verify-console-light: parseArgs handles defaults, --skip-build, --standalone, --help, and rejects unknown args', () => {
  assert.deepEqual(parseArgs([]), { help: false, skipBuild: false, standalone: false })
  assert.deepEqual(parseArgs(['--skip-build']), { help: false, skipBuild: true, standalone: false })
  assert.deepEqual(parseArgs(['--standalone']), { help: false, skipBuild: false, standalone: true })
  assert.deepEqual(parseArgs(['--standalone', '--skip-build']), { help: false, skipBuild: true, standalone: true })
  assert.deepEqual(parseArgs(['-h']), { help: true, skipBuild: false, standalone: false })
  assert.throws(() => parseArgs(['--bad']), /未知参数/)
})
