import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'

import { countMatches, findForbiddenArtifacts } from './run.mjs'

test('verify-property-tests: countMatches counts Go property test PASS lines accurately', () => {
  const sample = [
    '=== RUN   TestPropertySpaceID',
    '--- PASS: TestPropertySpaceID (0.01s)',
    '--- PASS: TestRegularUnit (0.00s)',
    '--- PASS: TestPropertyFileViewPath (0.02s)',
  ].join('\n')
  assert.equal(countMatches(sample, /^--- PASS: (TestProperty\S+)/gm), 2)
})

test('verify-property-tests: findForbiddenArtifacts detects fuzz and proptest-regressions dirs while ignoring clean dirs', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'verify-property-tests-'))
  try {
    fs.mkdirSync(path.join(tmp, 'pkg', 'testdata', 'fuzz'), { recursive: true })
    fs.mkdirSync(path.join(tmp, 'crate', 'proptest-regressions'), { recursive: true })
    fs.mkdirSync(path.join(tmp, 'node_modules', 'proptest-regressions'), { recursive: true })

    const found = findForbiddenArtifacts(tmp).map(p => path.relative(tmp, p).replace(/\\/g, '/')).sort()
    assert.deepEqual(found, ['crate/proptest-regressions', 'pkg/testdata/fuzz'])
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true })
  }
})
