import test from 'node:test'
import fc from 'fast-check'
import type { FileEntry } from '../../../api/types.ts'
import {
  breadcrumbSegments,
  decodeViewChoice,
  encodeViewChoice,
  flattenTree,
  formatBytes,
  splitTextLines,
} from './fileTreeModel.ts'

const SEED = 20261212
const OPTIONS = { seed: SEED, numRuns: 200 }

void test('encodeViewChoice 与 decodeViewChoice 对任意目标名保持无损往返', () => {
  fc.assert(
    fc.property(fc.constantFrom('space' as const, 'target' as const), fc.string(), (scope, target) => {
      const normalizedTarget = scope === 'space' ? '' : target
      const decoded = decodeViewChoice(encodeViewChoice(scope, normalizedTarget))
      return decoded.scope === scope && decoded.target === normalizedTarget
    }),
    OPTIONS,
  )
})

void test('breadcrumbSegments 的最后一段始终还原原始规范路径', () => {
  const seg = fc.stringMatching(/^[A-Za-z0-9._-]{1,12}$/)
  fc.assert(
    fc.property(fc.array(seg, { minLength: 1, maxLength: 6 }), parts => {
      const relPath = parts.join('/')
      const crumbs = breadcrumbSegments(relPath)
      return (
        crumbs.length === parts.length &&
        crumbs[crumbs.length - 1].path === relPath &&
        crumbs[crumbs.length - 1].isLast === true &&
        crumbs.slice(0, -1).every(item => item.isLast === false)
      )
    }),
    OPTIONS,
  )
})

void test('flattenTree 在无展开目录时条目数恒等于根目录条目数加可选折叠提示', () => {
  const entryArb: fc.Arbitrary<FileEntry> = fc.record({
    name: fc.stringMatching(/^[A-Za-z0-9._-]{1,10}$/),
    path: fc.stringMatching(/^[A-Za-z0-9._-]{1,10}$/),
    kind: fc.constantFrom('dir' as const, 'file' as const, 'symlink' as const, 'submodule' as const),
    ignored: fc.boolean(),
  })
  fc.assert(
    fc.property(fc.array(entryArb, { maxLength: 20 }), fc.nat({ max: 10 }), fc.boolean(), (entries, hidden, include) => {
      const nodes = flattenTree(entries, hidden, new Set(), new Map(), include)
      const expectFolded = !include && hidden > 0 ? 1 : 0
      return nodes.length === entries.length + expectFolded
    }),
    OPTIONS,
  )
})

void test('formatBytes 与 splitTextLines 对非负输入永不抛错且保持不变量', () => {
  fc.assert(
    fc.property(fc.integer({ min: 0, max: 100_000_000 }), n => {
      const text = formatBytes(n)
      return text.endsWith(' B') || text.endsWith(' KB') || text.endsWith(' MB')
    }),
    OPTIONS,
  )
  fc.assert(
    fc.property(fc.array(fc.stringMatching(/^[A-Za-z0-9 ]{0,16}$/), { minLength: 1, maxLength: 25 }), lines => {
      const withLF = splitTextLines(lines.join('\n') + '\n')
      const withCRLF = splitTextLines(lines.join('\r\n') + '\r\n')
      return withLF.length === lines.length && withCRLF.length === lines.length
    }),
    OPTIONS,
  )
})
