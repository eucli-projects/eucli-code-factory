// 生成器端到端单元测试：真实 eucli-cfd / eucli-cf-testdata 写盘，覆盖四个预设、
// 确定性、追加、重置、陌生目录防线与非法路径。全部产物落在系统临时目录。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { spawnSync } from 'node:child_process'
import test, { after } from 'node:test'
import { fileURLToPath } from 'node:url'

import { ensureBinaries } from '../../general-verification-tools/lib/binaries.mjs'
import { bulkSummary, compareFaultHashes, loadDataset } from '../../general-verification-tools/verify-testdata/lib/helpers.mjs'
import { findRepoRoot } from '../lib/paths.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = findRepoRoot(here)
const cli = path.join(repoRoot, '.dev-tools', 'eucli-testdata', 'cli.mjs')
const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'eucli-testdata-tests-'))
const binaries = ensureBinaries(repoRoot)

after(() => {
  fs.rmSync(tempRoot, { recursive: true, force: true })
  // 二进制产物由共享构建缓存管理，测试不删除。
})

function cliEnv() {
  const env = {}
  for (const [key, value] of Object.entries(process.env)) {
    if (key.startsWith('EUCLI_CF_')) continue
    env[key] = value
  }
  env.EUCLI_TESTDATA_BIN_DIR = binaries.dir
  return env
}

function runCli(args, { allowFailure = false } = {}) {
  const result = spawnSync(process.execPath, [cli, ...args], {
    cwd: repoRoot,
    env: cliEnv(),
    encoding: 'utf8',
    timeout: 10 * 60 * 1000,
    maxBuffer: 32 * 1024 * 1024,
  })
  if (result.error) throw result.error
  if (!allowFailure && result.status !== 0) {
    throw new Error(`生成器退出码 ${result.status}：${result.stdout}\n${result.stderr}`)
  }
  return result
}

function generateJson(args) {
  const result = runCli([...args, '--json'])
  return JSON.parse(result.stdout)
}

test('minimal：合法服务画像与最小上游仓库', { timeout: 300_000 }, () => {
  const out = path.join(tempRoot, 'minimal')
  const result = generateJson(['generate', '--out', out, '--preset', 'minimal'])
  assert.equal(result.mode, 'fresh')
  assert.deepEqual(result.topics, [])
  const marker = loadDataset(out)
  assert.ok(marker.base)
  assert.ok(fs.existsSync(path.join(out, 'server', 'server.toml')))
  const profile = JSON.parse(fs.readFileSync(path.join(out, 'server', 'service-profile.json'), 'utf8'))
  assert.match(profile.key, /^[0-9a-f]{64}$/)
  assert.equal(profile.port, marker.base.serverPort)
  assert.ok(fs.existsSync(path.join(out, ...marker.base.upstream.repo.split('/'), '.git')))
  const connection = fs.readFileSync(path.join(out, 'console', 'connection.toml'), 'utf8')
  assert.ok(connection.includes(`127.0.0.1:${profile.port}`))
  assert.ok(connection.includes(profile.key))
})

test('showcase：空间、分支、PR、任务、反馈与脏改动齐备', { timeout: 600_000 }, () => {
  const out = path.join(tempRoot, 'showcase')
  const result = generateJson(['generate', '--out', out, '--preset', 'showcase'])
  assert.deepEqual(result.topics, ['gitview', 'adapter', 'server-state', 'dirty-worktree'])
  const marker = loadDataset(out)
  assert.ok(fs.existsSync(path.join(out, 'upstream', 'gitview', 'gitview', '.git')))
  assert.ok(fs.existsSync(path.join(out, 'upstream', 'adapter', 'adapter', '.git')))

  const state = marker.serverState
  assert.equal(state.tasks.length, 4)
  assert.equal(state.branches.length, 4)
  assert.deepEqual(state.prs.map(pr => pr.status).sort(), ['closed', 'merged', 'open'])
  assert.deepEqual(state.feedbacks.map(item => item.status).sort(), ['dismissed', 'open', 'resolved'])

  for (const branch of state.branches) {
    const worktree = path.join(out, ...branch.worktree.split('/'))
    assert.ok(fs.existsSync(worktree), `分支工作树不存在：${worktree}`)
    assert.match(fs.readFileSync(path.join(worktree, '.env.local'), 'utf8'), /BRANCH=/)
    assert.match(fs.readFileSync(path.join(worktree, 'app.conf'), 'utf8'), /listen = \d+/)
  }

  const dirty = marker.dirtyWorktree
  assert.ok(dirty)
  assert.equal(dirty.branch, state.branches.find(branch => branch.dirtyTarget).name)
  assert.ok(dirty.staged.includes('dirty/modify-staged.txt'))
  assert.ok(dirty.unstaged.includes('dirty/modify-unstaged.txt'))
  assert.ok(dirty.unstaged.includes('dirty/untracked.txt'))
  for (const file of [...dirty.staged, ...dirty.unstaged]) {
    const full = path.join(out, ...dirty.worktree.split('/'), ...file.split('/'))
    if (path.basename(file).startsWith('delete-')) {
      assert.equal(fs.existsSync(full), false, `删除类脏改动不应留下文件：${file}`)
    } else {
      assert.ok(fs.existsSync(full), `脏改动文件不存在：${file}`)
    }
  }
})

test('bulk-random：同种子确定性、追加防重与重置', { timeout: 900_000 }, () => {
  const outA = path.join(tempRoot, 'stress-a')
  const outB = path.join(tempRoot, 'stress-b')
  generateJson(['generate', '--out', outA, '--preset', 'stress', '--seed', '4242', '--count', '1'])
  generateJson(['generate', '--out', outB, '--preset', 'stress', '--seed', '4242', '--count', '1'])
  assert.deepEqual(bulkSummary(loadDataset(outA)), bulkSummary(loadDataset(outB)))

  generateJson(['generate', '--out', outA, '--append', '--topic', 'bulk-random', '--count', '1'])
  const batches = loadDataset(outA).bulkRandom.batches
  assert.deepEqual(batches.map(batch => batch.batch), [1, 2])
  assert.notEqual(batches[0].planDigest, batches[1].planDigest)
  const names = batches.flatMap(batch => batch.branches.map(branch => branch.name))
  assert.equal(new Set(names).size, names.length, '追加后的分支名不得重复')

  generateJson(['generate', '--out', outB, '--reset', '--preset', 'minimal'])
  const reset = loadDataset(outB)
  assert.equal(reset.bulkRandom, null)
  assert.deepEqual(reset.topics, [])
  assert.equal(fs.existsSync(path.join(outB, 'spaces', 'basic-dev-space')), false, '重置后旧的开发空间必须被清掉')
})

test('faults：损坏样本内容固定、哈希清单自洽且不含基底', { timeout: 600_000 }, () => {
  const out = path.join(tempRoot, 'faults')
  const result = generateJson(['generate', '--out', out, '--preset', 'faults'])
  assert.deepEqual(result.topics, ['corrupt-adapter', 'corrupt-space'])
  const marker = loadDataset(out)
  assert.equal(marker.base, null)
  assert.equal(fs.existsSync(path.join(out, 'server')), false)

  const variants = marker.faults.corruptAdapter.variants
  assert.equal(variants.length, 2)
  for (const variant of variants) {
    const manifest = path.join(out, ...variant.repo.split('/'), '.dev-tools', 'adapter.toml')
    assert.ok(fs.existsSync(manifest))
  }
  const contract2 = fs.readFileSync(
    path.join(out, 'faults', 'corrupt-adapter', 'contract-2', '.dev-tools', 'adapter.toml'),
    'utf8',
  )
  assert.match(contract2, /^contract = 2$/m)
  const unknown = fs.readFileSync(
    path.join(out, 'faults', 'corrupt-adapter', 'unknown-key', '.dev-tools', 'adapter.toml'),
    'utf8',
  )
  assert.match(unknown, /^contract = 4$/m)
  assert.match(unknown, /\[commands\]/)

  const spaceRoot = path.join(out, 'faults', 'corrupt-space')
  const manifest = JSON.parse(fs.readFileSync(path.join(spaceRoot, 'manifest.json'), 'utf8'))
  const brokenConfig = manifest.spaces.find(space => space.role === 'broken-config')
  const brokenLedger = manifest.spaces.find(space => space.role === 'broken-ledger')
  const healthy = manifest.spaces.find(space => space.role === 'healthy')
  assert.throws(() =>
    JSON.parse(
      fs.readFileSync(
        path.join(spaceRoot, ...brokenLedger.root.split('/'), '.eucli-dev-space', 'registry', 'prs.json'),
        'utf8',
      ),
    ),
  )
  assert.ok(
    fs.readFileSync(path.join(spaceRoot, ...brokenConfig.root.split('/'), '.eucli-dev-space', 'eucli-dev-space.toml'), 'utf8').includes('id = "broken'),
  )
  assert.ok(fs.existsSync(path.join(spaceRoot, ...healthy.root.split('/'), 'healthy', 'app')))

  const samples = JSON.parse(fs.readFileSync(path.join(out, 'faults', 'samples.json'), 'utf8'))
  const compared = compareFaultHashes(path.join(out, 'faults'), samples.files)
  assert.equal(compared.ok, true, JSON.stringify(compared))
  assert.ok(compared.count > 10)
})

test('非法参数与非法路径一律退出码 2，且不产生目录', { timeout: 300_000 }, () => {
  const plainFile = path.join(tempRoot, 'plain.txt')
  fs.writeFileSync(plainFile, 'x')
  const insideRepo = path.join(repoRoot, `tmp-testdata-invalid-${process.pid}`)
  const cases = [
    ['generate', '--out', '', '--preset', 'minimal'],
    ['generate', '--out', repoRoot, '--preset', 'minimal'],
    ['generate', '--out', insideRepo, '--preset', 'minimal'],
    ['generate', '--out', plainFile, '--preset', 'minimal'],
    ['generate', '--out', path.join(tempRoot, 'nope'), '--append', '--reset'],
    ['generate', '--out', path.join(tempRoot, 'nope'), '--preset', 'nope'],
    ['generate', '--out', path.join(tempRoot, 'nope'), '--topic', 'nope'],
    ['generate', '--out', path.join(tempRoot, 'nope'), '--count', '0'],
    ['generate', '--out', path.join(tempRoot, 'nope'), '--seed', 'abc'],
    ['generate', '--out', path.join(tempRoot, 'nope'), '--bogus'],
    ['generate'],
    ['unknown-action'],
    [],
  ]
  for (const args of cases) {
    const result = runCli(args, { allowFailure: true })
    assert.equal(result.status, 2, `应以 2 拒绝：${args.join(' ') || '<空>'}（实际 ${result.status}）\n${result.stderr}`)
  }
  assert.equal(fs.existsSync(insideRepo), false)
  assert.equal(fs.existsSync(path.join(tempRoot, 'nope')), false)

  const foreign = path.join(tempRoot, 'foreign')
  fs.mkdirSync(foreign)
  fs.writeFileSync(path.join(foreign, 'keep.txt'), 'keep\n')
  for (const mode of ['--append', '--reset']) {
    const result = runCli(['generate', '--out', foreign, mode, '--preset', 'minimal'], { allowFailure: true })
    assert.equal(result.status, 2)
  }
  assert.equal(fs.readFileSync(path.join(foreign, 'keep.txt'), 'utf8'), 'keep\n')
  assert.equal(fs.existsSync(path.join(foreign, '.eucli-testdata.json')), false)
})
