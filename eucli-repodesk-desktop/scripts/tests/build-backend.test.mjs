import assert from 'node:assert/strict'
import path from 'node:path'
import test from 'node:test'

import { resolveGitviewTargetDir } from '../build-backend.mjs'

test('resolveGitviewTargetDir: 显式环境变量优先', () => {
  const got = resolveGitviewTargetDir('D:\\a\\repo\\eucli-rdd-gitview', {
    env: { EUCLI_GITVIEW_CARGO_TARGET_DIR: 'C:\\custom-target' },
    platform: 'win32',
  })
  assert.equal(got, 'C:\\custom-target')
})

test('resolveGitviewTargetDir: 短路径（如云端 CI 工作区）直接使用 crate 原生 target 以命中 rust-cache', () => {
  const crateDir = 'D:\\a\\eucli-repodesk\\eucli-repodesk\\eucli-rdd-gitview'
  const got = resolveGitviewTargetDir(crateDir, {
    env: {},
    platform: 'win32',
  })
  assert.equal(got, path.join(crateDir, 'target'))
})

test('resolveGitviewTargetDir: Windows 超长深工作树路径自动分流到短临时目录防 LNK1104', () => {
  const deepDir =
    'E:\\eucli-project\\eucli-dev-series\\eucli-repodesk-dev-space\\worktrees\\very-long-feature-branch-name-for-windows-limit\\eucli-rdd-gitview'
  const got = resolveGitviewTargetDir(deepDir, {
    env: {},
    platform: 'win32',
    tmpDir: 'C:\\Temp',
  })
  assert.ok(got.startsWith(path.join('C:\\Temp', 'eucli-rd-gitview-')), `unexpected dir: ${got}`)
  assert.ok(got.length < 60, `fallback dir should stay short: ${got}`)
})

test('resolveGitviewTargetDir: 非 Windows 平台始终使用 crate 原生 target', () => {
  const longUnix = '/home/runner/work/very/deep/nested/workspace/path/that/exceeds/one/hundred/characters/eucli-rdd-gitview'
  const got = resolveGitviewTargetDir(longUnix, {
    env: {},
    platform: 'linux',
  })
  assert.equal(got, path.join(longUnix, 'target'))
})
