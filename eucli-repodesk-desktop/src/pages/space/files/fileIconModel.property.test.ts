import test from 'node:test'
import fc from 'fast-check'
import {
  allReferencedSvgStems,
  resolveFileEntryIcon,
  type FileIconEntryKind,
  type FileIconThemeMode,
} from './fileIconModel.ts'

const SEED = 20270101
const OPTIONS = { seed: SEED, numRuns: 200 }
const VALID_STEMS = new Set(allReferencedSvgStems())

const kindArb = fc.constantFrom<FileIconEntryKind>('file', 'dir', 'symlink', 'submodule')
const modeArb = fc.constantFrom<FileIconThemeMode>('light', 'dark')
const dangerousNames = fc.constantFrom(
  'constructor',
  '__proto__',
  'toString',
  'valueOf',
  'hasOwnProperty',
  '.env',
  '.env.custom',
  'a.b.c.ts',
  '...',
  '/',
  '',
)
const nameArb = fc.oneof(dangerousNames, fc.string({ maxLength: 40 }))

void test('属性：任意文件名与原型链字面量永不抛错，且必落到已登记的官方 SVG 资产', () => {
  fc.assert(
    fc.property(nameArb, kindArb, fc.boolean(), modeArb, (name, kind, expanded, themeMode) => {
      const resolved = resolveFileEntryIcon({ name, kind, expanded, themeMode })
      return (
        typeof resolved.iconId === 'string' &&
        resolved.iconId.length > 0 &&
        typeof resolved.svgStem === 'string' &&
        VALID_STEMS.has(resolved.svgStem)
      )
    }),
    OPTIONS,
  )
})

void test('属性：传入纯文件名与带目录前缀的相对路径解析出完全相同的图标', () => {
  const segmentArb = fc
    .string({ minLength: 1, maxLength: 16 })
    .filter(seg => !seg.includes('/') && !seg.includes('\\'))
  fc.assert(
    fc.property(segmentArb, segmentArb, kindArb, fc.boolean(), modeArb, (dir, base, kind, expanded, themeMode) => {
      const bare = resolveFileEntryIcon({ name: base, kind, expanded, themeMode })
      const unixPath = resolveFileEntryIcon({ name: `${dir}/${base}`, kind, expanded, themeMode })
      const winPath = resolveFileEntryIcon({ name: `${dir}\\${base}`, kind, expanded, themeMode })
      return bare.svgStem === unixPath.svgStem && bare.svgStem === winPath.svgStem
    }),
    OPTIONS,
  )
})
