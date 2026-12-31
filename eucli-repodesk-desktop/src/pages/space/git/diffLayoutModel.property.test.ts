import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import { DiffRowCursor, parseDiffFromFile } from '@pierre/diffs'
import { projectDiffSide } from './diffLayoutModel.ts'

const lineArb = fc.stringMatching(/^[a-z0-9 _-]{0,16}$/)
const docArb = fc.array(lineArb, { minLength: 1, maxLength: 30 }).map(lines => `${lines.join('\n')}\n`)

function verifyProjectedCursor(
  projected: NonNullable<ReturnType<typeof projectDiffSide>>,
  side: 'old' | 'new',
  expanded: boolean,
  expectedChanges: number,
): void {
  const cursor: DiffRowCursor = new DiffRowCursor({
    diff: projected,
    diffStyle: 'unified',
    expandedHunks: expanded ? true : undefined,
  })
  const lines = side === 'old' ? projected.deletionLines : projected.additionLines
  let prevLineNumber = 0
  let changeCount = 0
  while (cursor.next()) {
    const rowType: string = cursor.type
    const isChange = rowType === 'change'
    const isSideChange =
      side === 'old' ? isChange && cursor.hasDeletion : isChange && cursor.hasAddition
    const hasWrongSideChange =
      side === 'old' ? isChange && cursor.hasAddition : isChange && cursor.hasDeletion
    assert.equal(hasWrongSideChange, false, `${side} 侧不得出现对侧变更行`)
    if (isSideChange) changeCount += 1
    const idx =
      side === 'old' && isSideChange ? cursor.deletionLineIndex : cursor.additionLineIndex
    const num =
      side === 'old' && isSideChange ? cursor.deletionLineNumber : cursor.additionLineNumber
    assert.ok(idx >= 0 && idx < lines.length)
    assert.equal(num, idx + 1)
    assert.ok(num > prevLineNumber, `${side} 侧行号未递增: ${num} <= ${prevLineNumber}`)
    prevLineNumber = num
  }
  assert.equal(changeCount, expectedChanges)
}

void test('属性：projectDiffSide 经真实 DiffRowCursor 遍历永不越界、行号与原文精确一致且单侧语义纯净', () => {
  fc.assert(
    fc.property(docArb, docArb, (oldText, newText) => {
      const meta = parseDiffFromFile(
        { name: 'sample.txt', contents: oldText },
        { name: 'sample.txt', contents: newText },
        { context: 2 },
      )
      const expectedDeleted = meta.hunks.reduce((sum, h) => sum + h.deletionLines, 0)
      const expectedAdded = meta.hunks.reduce((sum, h) => sum + h.additionLines, 0)

      for (const side of ['old', 'new'] as const) {
        const projected = projectDiffSide(meta, side)
        assert.ok(projected)
        const expected = side === 'old' ? expectedDeleted : expectedAdded
        verifyProjectedCursor(projected, side, false, expected)
        verifyProjectedCursor(projected, side, true, expected)
      }
    }),
    { numRuns: 150 },
  )
})
