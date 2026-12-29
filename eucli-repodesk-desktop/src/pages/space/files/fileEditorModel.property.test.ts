import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import { detectLineEnding, normalizeToLf, restoreLineEnding } from './fileEditorModel.ts'

const lineArb = fc.string({ maxLength: 32 }).map(s => s.replace(/[\r\n]/g, ''))

void test('纯 LF 与纯 CRLF 文本经 detect -> normalize -> restore 严格无损往返', () => {
  fc.assert(
    fc.property(fc.array(lineArb, { minLength: 1, maxLength: 20 }), fc.boolean(), (lines, useCrlf) => {
      const eol = useCrlf ? '\r\n' : '\n'
      const raw = lines.join(eol)
      const detected = detectLineEnding(raw)
      const roundtrip = restoreLineEnding(normalizeToLf(raw), detected)
      assert.equal(roundtrip, raw)
    }),
  )
})
