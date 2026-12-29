import assert from 'node:assert/strict'
import test from 'node:test'
import type { GitContent, GitFileChange, GitFilePair } from '../../../api/types.ts'
import { filePairOf } from './filePair.ts'
import { formatCommitTime } from './filePair.ts'

const change: GitFileChange = { path: 'src/a.ts', kind: 'modified', binary: false }

function pair(before: GitContent, after: GitContent): GitFilePair {
  return { before, after }
}

void test('filePairOf 对两侧都是文本时给出两个文件', () => {
  const files = filePairOf(change, pair({ kind: 'text', text: 'a\n' }, { kind: 'text', text: 'b\n' }))
  assert.equal(files.kind, 'both')
  if (files.kind !== 'both') return
  assert.equal(files.oldFile.name, 'src/a.ts')
  assert.equal(files.oldFile.contents, 'a\n')
  assert.equal(files.newFile.contents, 'b\n')
})

void test('filePairOf 把不存在的一侧表达为新增或删除', () => {
  const added = filePairOf(change, pair({ kind: 'absent' }, { kind: 'text', text: 'new\n' }))
  assert.equal(added.kind, 'added')
  const deleted = filePairOf(change, pair({ kind: 'text', text: 'old\n' }, { kind: 'absent' }))
  assert.equal(deleted.kind, 'deleted')
})

void test('filePairOf 对二进制、过大和两侧都缺失给出说明', () => {
  assert.deepEqual(filePairOf(change, pair({ kind: 'binary', size: 10 }, { kind: 'binary', size: 10 })), {
    kind: 'note',
    note: '二进制文件，不显示内容',
  })
  assert.equal(filePairOf(change, pair({ kind: 'tooLarge', size: 1 }, { kind: 'absent' })).kind, 'note')
  assert.equal(filePairOf(change, pair({ kind: 'absent' }, { kind: 'absent' })).kind, 'note')
})

void test('filePairOf 改名时两侧各用自己的路径', () => {
  const renamed: GitFileChange = { path: 'src/new.ts', oldPath: 'src/old.ts', kind: 'renamed', binary: false }
  const files = filePairOf(renamed, pair({ kind: 'text', text: 'x' }, { kind: 'text', text: 'x' }))
  assert.equal(files.kind, 'both')
  if (files.kind !== 'both') return
  assert.equal(files.oldFile.name, 'src/old.ts')
  assert.equal(files.newFile.name, 'src/new.ts')
})

void test('formatCommitTime 把秒转成本地 MM-DD HH:mm', () => {
  const local = new Date(2026, 10, 19, 9, 5)
  assert.equal(formatCommitTime(Math.floor(local.getTime() / 1000)), '11-19 09:05')
  assert.equal(formatCommitTime(0), '—')
  assert.equal(formatCommitTime(Number.NaN), '—')
})
