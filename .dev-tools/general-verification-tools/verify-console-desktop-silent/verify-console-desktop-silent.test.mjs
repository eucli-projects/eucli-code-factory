import assert from 'node:assert/strict'
import path from 'node:path'
import test from 'node:test'

import { parseArgs } from './run.mjs'

test('verify-console-desktop-silent: parseArgs handles defaults, flags, and rejects invalid args', () => {
  assert.deepEqual(parseArgs([]), { skipBuild: false, appDir: '', help: false })
  assert.deepEqual(parseArgs(['--skip-build', '--app-dir', 'pkg']), {
    skipBuild: true,
    appDir: path.resolve('pkg'),
    help: false,
  })
  assert.deepEqual(parseArgs(['--help']), { skipBuild: false, appDir: '', help: true })
  assert.throws(() => parseArgs(['--app-dir']), /缺少路径/)
  assert.throws(() => parseArgs(['--unknown']), /未知参数/)
})
