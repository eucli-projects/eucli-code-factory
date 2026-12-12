import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const scriptPath = path.join(scriptDir, 'run.mjs')

// 陷阱凭据在运行时拼接，避免测试源码本身被静态扫描命中。
const trapToken = ['ghp', '_', '9fK2mQ7xR4tY8pL3vN', '6bC1dZ5wH0jS2gA4eU'].join('')

function runScan(args) {
  return spawnSync(process.execPath, [scriptPath, ...args], {
    encoding: 'utf8',
    windowsHide: true,
    maxBuffer: 64 * 1024 * 1024,
  })
}

function runGit(cwd, args) {
  const result = spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true })
  assert.equal(result.status, 0, `git ${args.join(' ')} 失败：${result.stderr}`)
}

function withTempDir(testBody) {
  const dir = mkdtempSync(path.join(os.tmpdir(), 'eucli-secret-scan-test-'))
  try {
    return testBody(dir)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

function assertTrapDetected(result) {
  assert.equal(result.status, 1, `应发现陷阱凭据：\n${result.stdout}\n${result.stderr}`)
  const output = `${result.stdout}\n${result.stderr}`
  assert.match(output, /FAIL secret-scan:/, '必须以 FAIL 报告泄漏')
  assert.equal(output.includes(trapToken), false, '--redact 必须保证输出不包含凭据原文')
  assert.match(output, /github-pat/, `应指出命中的规则：${output}`)
}

test('dir 模式：干净目录 0 leaks', () => {
  withTempDir(dir => {
    writeFileSync(path.join(dir, 'readme.txt'), '普通说明，不含凭据。\n')
    const result = runScan(['dir', '--source', dir])
    assert.equal(result.status, 0, result.stderr)
    assert.match(result.stdout, /PASS secret-scan:dir（0 leaks）/)
  })
})

test('dir 模式：真实 gitleaks 在隔离临时目录捕获陷阱凭据', () => {
  withTempDir(dir => {
    writeFileSync(path.join(dir, 'credentials.txt'), `token = ${trapToken}\n`)
    assertTrapDetected(runScan(['dir', '--source', dir]))
  })
})

test('staged 模式：暂存区里的陷阱凭据被捕获', () => {
  withTempDir(dir => {
    runGit(dir, ['init', '-q'])
    writeFileSync(path.join(dir, 'credentials.txt'), `token = ${trapToken}\n`)
    runGit(dir, ['add', 'credentials.txt'])
    assertTrapDetected(runScan(['staged', '--source', dir]))
  })
})

test('git 模式：历史提交里的陷阱凭据被捕获', () => {
  withTempDir(dir => {
    runGit(dir, ['init', '-q'])
    writeFileSync(path.join(dir, 'credentials.txt'), `token = ${trapToken}\n`)
    runGit(dir, ['add', 'credentials.txt'])
    runGit(dir, ['-c', 'user.name=测试', '-c', 'user.email=test@example.invalid', 'commit', '-q', '-m', '陷阱'])
    assertTrapDetected(runScan(['git', '--source', dir]))
  })
})

test('--help 输出用法且不执行扫描', () => {
  const result = runScan(['--help'])
  assert.equal(result.status, 0, result.stderr)
  assert.match(result.stdout, /verify-secret-scan\/run\.mjs/)
  assert.match(result.stdout, /dir/)
})
