import assert from 'node:assert/strict'
import test from 'node:test'
import type { GitFileChange } from '../../../api/types.ts'
import type { FileEntry } from './FileDiffView.tsx'
import { areFileEntriesEqual, buildCodeViewDiffItems, contentVersion } from './diffItems.ts'

function textEntry(before: string, after: string): FileEntry {
  return {
    before: { kind: 'text', text: before },
    after: { kind: 'text', text: after },
  }
}

const sampleChange: GitFileChange = {
  path: 'dirty/modify-unstaged.txt',
  kind: 'modified',
  binary: false,
  stats: { added: 1, removed: 0 },
}

void test('同一路径文件内容继续改动时 id 不变且 version 变化，驱动 CodeView 原地重绘', () => {
  const first = buildCodeViewDiffItems(
    [sampleChange],
    new Map([[sampleChange.path, textEntry('base\n', 'base\nline1\n')]]),
  )
  const second = buildCodeViewDiffItems(
    [sampleChange],
    new Map([[sampleChange.path, textEntry('base\n', 'base\nline1\nLIVE_DIFF_REALTIME_LINE\n')]]),
  )
  assert.equal(first.length, 1)
  assert.equal(second.length, 1)
  assert.equal(first[0]?.id, sampleChange.path)
  assert.equal(second[0]?.id, sampleChange.path)
  assert.notEqual(second[0]?.version, first[0]?.version)
  assert.ok(second[0]?.fileDiff.additionLines.join('').includes('LIVE_DIFF_REALTIME_LINE'))
})

void test('增删行数不变的原地替换编辑同样触发不同 version', () => {
  const a = contentVersion({ name: 'a.txt', contents: 'base\n' }, { name: 'a.txt', contents: 'alpha\n' })
  const b = contentVersion({ name: 'a.txt', contents: 'base\n' }, { name: 'a.txt', contents: 'bravo\n' })
  assert.notEqual(a, b)
})

void test('内容未变时 version 严格稳定，改回原文后也能继续检测到变化', () => {
  const v1 = contentVersion({ name: 'a.txt', contents: 'base\n' }, { name: 'a.txt', contents: 'v1\n' })
  const v1Again = contentVersion({ name: 'a.txt', contents: 'base\n' }, { name: 'a.txt', contents: 'v1\n' })
  const v2 = contentVersion({ name: 'a.txt', contents: 'base\n' }, { name: 'a.txt', contents: 'v2\n' })
  assert.equal(v1, v1Again)
  assert.notEqual(v1, v2)
  assert.equal(Number.isSafeInteger(v1), true)
  assert.equal(Number.isSafeInteger(v2), true)
})

void test('areFileEntriesEqual 精确识别内容是否发生真实变动', () => {
  const m1 = new Map<string, FileEntry>([['a.txt', textEntry('old', 'new')]])
  const m2 = new Map<string, FileEntry>([['a.txt', textEntry('old', 'new')]])
  const m3 = new Map<string, FileEntry>([['a.txt', textEntry('old', 'new2')]])
  const m4 = new Map<string, FileEntry>([['a.txt', { error: 'boom' }]])

  assert.equal(areFileEntriesEqual(m1, m2), true)
  assert.equal(areFileEntriesEqual(m1, m3), false)
  assert.equal(areFileEntriesEqual(m1, m4), false)
})
