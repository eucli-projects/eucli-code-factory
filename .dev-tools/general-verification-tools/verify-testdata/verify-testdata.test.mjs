// verify-testdata 的纯函数单元测试：数据集摘要读取、故障样本搬迁与 SHA256 复核。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import test, { after } from 'node:test'

import {
  bulkSummary,
  compareFaultHashes,
  hashFaultTree,
  loadDataset,
  relocateFaultSample,
} from './lib/helpers.mjs'

const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'verify-testdata-tests-'))

after(() => {
  fs.rmSync(tempRoot, { recursive: true, force: true })
})

function writeJson(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true })
  fs.writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`, 'utf8')
}

function makeDataset(root) {
  fs.mkdirSync(path.join(root, 'server'), { recursive: true })
  writeJson(path.join(root, '.eucli-testdata.json'), {
    generator: 'eucli-testdata',
    schema: 1,
    seed: 1,
    count: 1,
    upstreams: {},
    bulkRandom: {
      spaceId: 'space-1',
      batches: [
        {
          batch: 1,
          seed: 7,
          count: 2,
          planDigest: 'plan-a',
          contentDigest: 'content-a',
          tasks: ['002-b', '001-a'],
          branches: [{ name: '002-b/x' }, { name: '001-a/y' }],
          feedbacks: [
            { kind: 'bug', status: 'open', title: 'b' },
            { kind: 'idea', status: 'resolved', title: 'a' },
          ],
        },
      ],
    },
  })
}

test('loadDataset 只接受本生成器标记', () => {
  const good = path.join(tempRoot, 'good')
  fs.mkdirSync(good)
  makeDataset(good)
  assert.equal(loadDataset(good).generator, 'eucli-testdata')

  const foreign = path.join(tempRoot, 'foreign')
  fs.mkdirSync(foreign)
  writeJson(path.join(foreign, '.eucli-testdata.json'), { generator: 'other', schema: 1 })
  assert.throws(() => loadDataset(foreign), /不是 eucli-testdata 数据集/)

  const absent = path.join(tempRoot, 'absent')
  fs.mkdirSync(absent)
  assert.throws(() => loadDataset(absent), /不是 eucli-testdata 数据集/)
})

test('bulkSummary 只保留确定性相关字段并排序', () => {
  const out = path.join(tempRoot, 'summary')
  makeDataset(out)
  const summary = bulkSummary(loadDataset(out))
  assert.equal(summary.length, 1)
  assert.deepEqual(summary[0].tasks, ['002-b', '001-a'])
  assert.deepEqual(summary[0].branches, ['001-a/y', '002-b/x'])
  assert.deepEqual(summary[0].feedbacks, ['bug:open:b', 'idea:resolved:a'])
  summary[0].tasks.push('mutated')
  assert.equal(loadDataset(out).bulkRandom.batches[0].tasks.length, 2, '摘要副本不得污染原数据')
})

test('relocateFaultSample 只改副本：端口与 spaces.json 根路径', () => {
  const sample = path.join(tempRoot, 'sample')
  const oldRoot = path.join(sample, 'spaces', 'space-a')
  fs.mkdirSync(path.join(oldRoot, '.eucli-dev-space'), { recursive: true })
  fs.writeFileSync(path.join(oldRoot, '.eucli-dev-space', 'eucli-dev-space.toml'), 'format = 2\n')
  writeJson(path.join(sample, 'server', 'service-profile.json'), { port: 1000, key: 'a'.repeat(64) })
  writeJson(path.join(sample, 'server', 'spaces.json'), [{ id: 'id-a', root: oldRoot }])
  const beforeProfile = fs.readFileSync(path.join(sample, 'server', 'service-profile.json'), 'utf8')

  const work = path.join(tempRoot, 'work')
  const relocated = relocateFaultSample({
    sampleRoot: sample,
    workRoot: work,
    port: 4321,
    spaces: [{ spaceId: 'id-a', root: 'spaces/space-a' }],
  })
  const profile = JSON.parse(fs.readFileSync(path.join(work, 'server', 'service-profile.json'), 'utf8'))
  assert.equal(profile.port, 4321)
  assert.equal(profile.key, 'a'.repeat(64))
  const spaces = JSON.parse(fs.readFileSync(path.join(work, 'server', 'spaces.json'), 'utf8'))
  assert.equal(spaces[0].root, path.join(work, 'spaces', 'space-a'))
  assert.ok(fs.existsSync(path.join(spaces[0].root, '.eucli-dev-space', 'eucli-dev-space.toml')))
  assert.equal(fs.readFileSync(path.join(sample, 'server', 'service-profile.json'), 'utf8'), beforeProfile)
  assert.equal(relocated.profile.port, 4321)

  assert.throws(
    () => relocateFaultSample({
      sampleRoot: sample,
      workRoot: path.join(tempRoot, 'work-b'),
      port: 1,
      spaces: [{ spaceId: 'unknown', root: 'spaces/space-a' }],
    }),
    /未登记空间/,
  )
})

test('compareFaultHashes 检出修改、缺失与新增文件', () => {
  const root = path.join(tempRoot, 'hashes')
  fs.mkdirSync(path.join(root, 'corrupt-adapter', 'contract-2', '.git'), { recursive: true })
  fs.writeFileSync(path.join(root, 'corrupt-adapter', 'contract-2', 'adapter.toml'), 'contract = 2\n')
  fs.writeFileSync(path.join(root, 'corrupt-adapter', 'contract-2', '.git', 'HEAD'), 'ignored\n')
  const declared = hashFaultTree(root)
  assert.equal(Object.keys(declared).length, 1)
  assert.equal(compareFaultHashes(root, declared).ok, true)

  const target = path.join(root, 'corrupt-adapter', 'contract-2', 'adapter.toml')
  fs.writeFileSync(target, 'contract = 4\n')
  const changed = compareFaultHashes(root, declared)
  assert.equal(changed.ok, false)
  assert.deepEqual(changed.changed, ['corrupt-adapter/contract-2/adapter.toml'])

  fs.writeFileSync(target, 'contract = 2\n')
  fs.writeFileSync(path.join(root, 'extra.txt'), 'x')
  assert.deepEqual(compareFaultHashes(root, declared).extra, ['extra.txt'])

  fs.rmSync(path.join(root, 'extra.txt'))
  fs.rmSync(target)
  assert.deepEqual(compareFaultHashes(root, declared).missing, ['corrupt-adapter/contract-2/adapter.toml'])
})
