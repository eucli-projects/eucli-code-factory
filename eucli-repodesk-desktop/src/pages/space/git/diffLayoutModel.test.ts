import assert from 'node:assert/strict'
import test from 'node:test'
import { DiffRowCursor, parseDiffFromFile } from '@pierre/diffs'
import { DIFF_LAYOUT_OPTIONS, parseDiffLayoutMode, projectDiffSide } from './diffLayoutModel.ts'

type WalkedRow = {
  kind: 'context' | 'deletion' | 'addition'
  lineNumber: number
  text: string
  collapsedBefore: number
}

function walkUnified(diff: NonNullable<ReturnType<typeof projectDiffSide>>, expanded: boolean): WalkedRow[] {
  const cursor = new DiffRowCursor({
    diff,
    diffStyle: 'unified',
    expandedHunks: expanded ? true : undefined,
  })
  const rows: WalkedRow[] = []
  while (cursor.next()) {
    const kind: WalkedRow['kind'] =
      cursor.type === 'change'
        ? cursor.hasAddition
          ? 'addition'
          : 'deletion'
        : 'context'
    const isDelOnly = kind === 'deletion'
    const lineIndex = isDelOnly ? cursor.deletionLineIndex : cursor.additionLineIndex
    const lineNumber = isDelOnly ? cursor.deletionLineNumber : cursor.additionLineNumber
    const lines = isDelOnly ? diff.deletionLines : diff.additionLines
    assert.ok(lineIndex >= 0 && lineIndex < lines.length, `行索引越界: ${lineIndex} / ${lines.length}`)
    assert.equal(lineNumber, lineIndex + 1, `行号应严格等于 1-based 原文行号: ${lineNumber} vs ${lineIndex + 1}`)
    rows.push({ kind, lineNumber, text: lines[lineIndex], collapsedBefore: cursor.collapsedBefore })
  }
  return rows
}

void test('DIFF_LAYOUT_OPTIONS 按行内统一（默认）、上下分栏、左右分栏排序', () => {
  assert.deepEqual(
    DIFF_LAYOUT_OPTIONS.map(o => o.value),
    ['unified', 'stacked', 'split'],
  )
  assert.equal(parseDiffLayoutMode('unified'), 'unified')
  assert.equal(parseDiffLayoutMode('stacked'), 'stacked')
  assert.equal(parseDiffLayoutMode('split'), 'split')
  assert.equal(parseDiffLayoutMode('other'), undefined)
})

void test('projectDiffSide 对修改文件分别精准投影旧侧（红删）与新侧（绿增）并保持真实行号零错位', () => {
  const oldText = ['line 1', 'line 2', 'old line 3', 'line 4', 'line 5'].join('\n') + '\n'
  const newText = ['line 1', 'line 2', 'new line 3a', 'new line 3b', 'line 4', 'line 5'].join('\n') + '\n'
  const meta = parseDiffFromFile(
    { name: 'demo.ts', contents: oldText },
    { name: 'demo.ts', contents: newText },
    { context: 2 },
  )

  const oldProj = projectDiffSide(meta, 'old')
  const newProj = projectDiffSide(meta, 'new')
  assert.ok(oldProj)
  assert.ok(newProj)

  const oldRows = walkUnified(oldProj, false)
  assert.deepEqual(
    oldRows.map(r => [r.kind, r.lineNumber, r.text.trim(), r.collapsedBefore]),
    [
      ['context', 1, 'line 1', 0],
      ['context', 2, 'line 2', 0],
      ['deletion', 3, 'old line 3', 0],
      ['context', 4, 'line 4', 0],
      ['context', 5, 'line 5', 0],
    ],
  )

  const newRows = walkUnified(newProj, false)
  assert.deepEqual(
    newRows.map(r => [r.kind, r.lineNumber, r.text.trim(), r.collapsedBefore]),
    [
      ['context', 1, 'line 1', 0],
      ['context', 2, 'line 2', 0],
      ['addition', 3, 'new line 3a', 0],
      ['addition', 4, 'new line 3b', 0],
      ['context', 5, 'line 4', 0],
      ['context', 6, 'line 5', 0],
    ],
  )
})

void test('projectDiffSide 对纯新增与纯删除文件返回空侧占位而不报错', () => {
  const addedMeta = parseDiffFromFile(null, { name: 'new.md', contents: 'hello\nworld\n' })
  assert.equal(projectDiffSide(addedMeta, 'old'), null)
  const addedNew = projectDiffSide(addedMeta, 'new')
  assert.ok(addedNew)
  const addedRows = walkUnified(addedNew, true)
  assert.equal(addedRows.length, 2)
  assert.equal(addedRows.every(r => r.kind === 'addition'), true)

  const deletedMeta = parseDiffFromFile({ name: 'old.md', contents: 'bye\n' }, null)
  assert.equal(projectDiffSide(deletedMeta, 'new'), null)
  const deletedOld = projectDiffSide(deletedMeta, 'old')
  assert.ok(deletedOld)
  const deletedRows = walkUnified(deletedOld, true)
  assert.equal(deletedRows.length, 1)
  assert.equal(deletedRows[0].kind, 'deletion')
})
