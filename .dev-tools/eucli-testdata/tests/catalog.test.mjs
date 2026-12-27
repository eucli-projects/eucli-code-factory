// 能力清单与路径防线的纯单元测试：不构建产物、不启动服务、不写工作区。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { spawnSync } from 'node:child_process'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  catalogDocument,
  DEFAULT_COUNT,
  DEFAULT_SEED,
  normalizeCount,
  normalizeSeed,
  resolveSelection,
  SCHEMA,
} from '../lib/catalog.mjs'
import { UsageError } from '../lib/errors.mjs'
import { findRepoRoot, isWithin, realPathOf, resolveSafeOutput } from '../lib/paths.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = findRepoRoot(here)
const cli = path.join(repoRoot, '.dev-tools', 'eucli-testdata', 'cli.mjs')

test('list --json 输出稳定清单', () => {
  const result = spawnSync(process.execPath, [cli, 'list', '--json'], { encoding: 'utf8' })
  assert.equal(result.status, 0, result.stderr)
  const doc = JSON.parse(result.stdout)
  assert.equal(doc.generator, 'eucli-testdata')
  assert.equal(doc.schema, SCHEMA)
  assert.equal(doc.defaultSeed, DEFAULT_SEED)
  assert.equal(doc.defaultCount, DEFAULT_COUNT)
  assert.deepEqual(Object.keys(doc.presets).sort(), ['faults', 'minimal', 'showcase', 'stress'])
  assert.equal(doc.presets.minimal.base, true)
  assert.equal(doc.presets.faults.base, false)
  for (const topic of ['gitview', 'server-state', 'dirty-worktree', 'bulk-random', 'corrupt-space']) {
    assert.ok(doc.topics[topic], `清单缺少 ${topic}`)
  }
  assert.equal(doc.topics.adapter, undefined)
  assert.equal(doc.topics['corrupt-adapter'], undefined)
  const plain = spawnSync(process.execPath, [cli, 'list'], { encoding: 'utf8' })
  assert.equal(plain.status, 0, plain.stderr)
  for (const topic of Object.keys(doc.topics)) {
    assert.ok(plain.stdout.includes(topic), `list 文本清单缺少主题名 ${topic}`)
  }
})

test('预设解析与依赖补齐', () => {
  assert.deepEqual(resolveSelection({ preset: 'minimal' }), {
    preset: 'minimal',
    topics: [],
    needsBase: true,
  })
  assert.deepEqual(resolveSelection({ preset: 'showcase' }).topics, [
    'gitview',
    'server-state',
    'dirty-worktree',
  ])
  assert.deepEqual(resolveSelection({ preset: 'stress' }).topics, ['bulk-random'])
  assert.deepEqual(resolveSelection({ preset: 'faults' }), {
    preset: 'faults',
    topics: ['corrupt-space'],
    needsBase: false,
  })
  // 单点直调 dirty-worktree 时自动补齐 server-state 与 gitview。
  assert.deepEqual(resolveSelection({ topics: ['dirty-worktree'] }).topics, [
    'gitview',
    'server-state',
    'dirty-worktree',
  ])
  // 主题顺序与用户输入顺序无关。
  assert.deepEqual(
    resolveSelection({ topics: ['bulk-random', 'gitview', 'conflict'] }).topics,
    ['gitview', 'conflict', 'bulk-random'],
  )
  // 叠加正常主题后，faults 也要铺基底。
  assert.equal(resolveSelection({ preset: 'faults', topics: ['gitview'] }).needsBase, true)
  assert.throws(() => resolveSelection({ preset: 'nope' }), UsageError)
  assert.throws(() => resolveSelection({ topics: ['nope'] }), UsageError)
})

test('种子与计数校验', () => {
  assert.equal(normalizeSeed('20261212'), 20261212)
  assert.equal(normalizeSeed('-3'), -3)
  assert.throws(() => normalizeSeed('1.5'), UsageError)
  assert.throws(() => normalizeSeed('abc'), UsageError)
  assert.equal(normalizeCount('1'), 1)
  assert.equal(normalizeCount('100'), 100)
  assert.throws(() => normalizeCount('0'), UsageError)
  assert.throws(() => normalizeCount('101'), UsageError)
  assert.throws(() => normalizeCount('2.5'), UsageError)
})

test('路径防线：拒绝源码树、主目录、系统目录与普通文件', () => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'eucli-testdata-paths-'))
  try {
    const options = { repoRoot }
    assert.throws(() => resolveSafeOutput('', options), UsageError)
    assert.throws(() => resolveSafeOutput('   ', options), UsageError)
    assert.throws(() => resolveSafeOutput(repoRoot, options), UsageError)
    assert.throws(() => resolveSafeOutput(path.join(repoRoot, 'tmp-out'), options), UsageError)
    assert.throws(() => resolveSafeOutput(path.dirname(repoRoot), options), UsageError)
    assert.throws(() => resolveSafeOutput(os.homedir(), options), UsageError)
    assert.throws(() => resolveSafeOutput(path.parse(repoRoot).root, options), UsageError)

    const file = path.join(temp, 'plain.txt')
    fs.writeFileSync(file, 'x')
    assert.throws(() => resolveSafeOutput(file, options), UsageError)

    const accepted = resolveSafeOutput(path.join(temp, 'dataset'), options)
    assert.equal(fs.existsSync(accepted), false, '校验通过不等于创建目录')
  } finally {
    fs.rmSync(temp, { recursive: true, force: true })
  }
})

test('路径防线：与宿主机数据目录、系统目录重叠一律拒绝', () => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'eucli-testdata-paths2-'))
  try {
    const host = path.join(temp, 'host-data')
    fs.mkdirSync(host)
    const options = { repoRoot, hostDataDirs: [host] }
    assert.throws(() => resolveSafeOutput(host, options), UsageError)
    assert.throws(() => resolveSafeOutput(path.join(host, 'inner'), options), UsageError)
    assert.throws(() => resolveSafeOutput(temp, options), UsageError)

    const systemRoot = process.env.SystemRoot
    if (systemRoot) {
      assert.throws(() => resolveSafeOutput(path.join(systemRoot, 'eucli-testdata'), options), UsageError)
    }
    const ok = resolveSafeOutput(path.join(temp, 'fine'), options)
    assert.ok(isWithin(realPathOf(temp), ok))
  } finally {
    fs.rmSync(temp, { recursive: true, force: true })
  }
})

test('catalogDocument 返回副本，调用方修改不会污染注册表', () => {
  const first = catalogDocument()
  first.topics.gitview.description = '被改了'
  assert.notEqual(catalogDocument().topics.gitview.description, '被改了')
})
