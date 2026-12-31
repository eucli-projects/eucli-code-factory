import test from 'node:test'
import fc from 'fast-check'
import { getSharedHighlighter } from '@pierre/diffs'
import { tokenizeCodeLines } from './codeHighlightModel.ts'

const SEED = 20270102
const OPTIONS = { seed: SEED, numRuns: 120 }

const lineArb = fc
  .array(
    fc.constantFrom(
      'a', 'b', '1', '2', ' ', '\t', ':', '=', '"', '#', '/', '{', '}', '(', ')', '-', '_', '.', '中', '文',
    ),
    { maxLength: 32 },
  )
  .map(chars => chars.join(''))

void test('属性：Shiki 逐行着色后的 token 拼接与原文本逐行 100% 字节一致（保障透明编辑层光标零错位）', async () => {
  const langs = ['yml', 'typescript', 'json', 'dotenv'] as const
  const highlighter = await getSharedHighlighter({
    themes: ['pierre-light', 'pierre-dark'],
    langs: [...langs],
  })

  fc.assert(
    fc.property(
      fc.array(lineArb, { minLength: 1, maxLength: 12 }),
      fc.constantFrom('\n', '\r\n'),
      fc.constantFrom(...langs),
      fc.constantFrom<'pierre-light' | 'pierre-dark'>('pierre-light', 'pierre-dark'),
      (rawLines, eol, lang, theme) => {
        const code = rawLines.join(eol)
        const tokenized = tokenizeCodeLines(highlighter, code, lang, theme)
        if (tokenized.length !== rawLines.length) return false
        for (let i = 0; i < rawLines.length; i += 1) {
          const joined = tokenized[i].map(token => token.content).join('')
          if (joined !== rawLines[i]) return false
        }
        return true
      },
    ),
    OPTIONS,
  )
})
