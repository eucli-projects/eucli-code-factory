import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'

import {
  ensurePlaceholderFile,
  parseArgs,
  removeCreatedPlaceholders,
  selectSteps,
  steps,
} from './run.mjs'
import { resolveCargoTargetDir } from '../lib/binaries.mjs'

test('verify-app-lint: parseArgs handles defaults, --only, --help, and rejects invalid flags', () => {
  assert.deepEqual(parseArgs([]), { help: false, only: [] })
  assert.deepEqual(parseArgs(['--only', 'console:eslint', '--only=clippy:gitview']), {
    help: false,
    only: ['console:eslint', 'clippy:gitview'],
  })
  assert.deepEqual(parseArgs(['--help']), { help: true, only: [] })
  assert.throws(() => parseArgs(['--only']), /缺少项名/)
  assert.throws(() => parseArgs(['--only=']), /缺少项名/)
  assert.throws(() => parseArgs(['--unknown']), /未知参数/)
})

test('verify-app-lint: selectSteps filters known steps and rejects unknown step names', () => {
  assert.equal(selectSteps([]).length, steps.length)
  assert.deepEqual(
    selectSteps(['console:eslint', 'fmt:gitview']).map(s => s.name),
    ['fmt:gitview', 'console:eslint'],
  )
  assert.throws(() => selectSteps(['nonexistent:step']), /未知静态项/)
})

test('verify-app-lint: temporary placeholders are created only when missing and cleaned up cleanly', () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'verify-app-lint-test-'))
  try {
    const existing = path.join(tmp, 'existing.txt')
    fs.writeFileSync(existing, 'keep-me', 'utf8')
    const nested = path.join(tmp, 'dist', 'nested', 'index.html')

    const createdFiles = []
    const createdDirs = []
    ensurePlaceholderFile(existing, 'overwrite-attempt', createdFiles, createdDirs)
    ensurePlaceholderFile(nested, '<html/>', createdFiles, createdDirs)

    assert.equal(fs.readFileSync(existing, 'utf8'), 'keep-me')
    assert.equal(fs.existsSync(nested), true)
    assert.deepEqual(createdFiles, [nested])
    assert.equal(createdDirs.length, 2)

    removeCreatedPlaceholders(createdFiles, createdDirs)
    assert.equal(fs.existsSync(nested), false)
    assert.equal(fs.existsSync(path.join(tmp, 'dist')), false)
    assert.equal(fs.readFileSync(existing, 'utf8'), 'keep-me')
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true })
  }
})

test('binaries: resolveCargoTargetDir reuses native target on short paths and falls back to tmpdir only on deep Windows paths', () => {
  const shortCrate = 'D:\\a\\eucli-repodesk\\eucli-repodesk\\eucli-rdd-gitview'
  assert.equal(
    resolveCargoTargetDir(shortCrate, { prefix: 'eucli-rd-gitview', env: {}, platform: 'win32' }),
    path.join(shortCrate, 'target'),
  )
  assert.equal(
    resolveCargoTargetDir(shortCrate, {
      prefix: 'eucli-rd-gitview',
      envVar: 'EUCLI_GITVIEW_CARGO_TARGET_DIR',
      env: { EUCLI_GITVIEW_CARGO_TARGET_DIR: 'C:\\override' },
      platform: 'win32',
    }),
    'C:\\override',
  )
  const deepCrate =
    'E:\\eucli-project\\eucli-dev-series\\eucli-repodesk-dev-space\\worktrees\\very-long-branch-exceeding-windows-safe-path-limit\\eucli-rdd-gitview'
  const fallback = resolveCargoTargetDir(deepCrate, {
    prefix: 'eucli-rd-gitview',
    env: {},
    platform: 'win32',
    tmpDir: 'C:\\Temp',
  })
  assert.ok(fallback.startsWith(path.join('C:\\Temp', 'eucli-rd-gitview-')), `unexpected fallback: ${fallback}`)
  assert.ok(fallback.length < 60, `fallback must remain short: ${fallback}`)
})
