import assert from 'node:assert/strict'
import test from 'node:test'
import {
  computePopoverPlacement,
  findSelectedIndex,
  flattenSelectSections,
  initialActiveIndex,
  moveActiveIndex,
  normalizeSelectSections,
  type SelectOption,
  type SelectSection,
} from './selectModel.ts'

const SAMPLE_OPTIONS: SelectOption[] = [
  { value: 'main', label: 'main', badges: [{ text: '主分支', tone: 'accent' }] },
  { value: 'broken', label: 'broken', disabled: true },
  { value: 'feat', label: 'feat/ui' },
  { value: 'docs', label: 'docs/readme' },
]

void test('normalizeSelectSections 与 flattenSelectSections 保持选项顺序', () => {
  const flatSections = normalizeSelectSections(SAMPLE_OPTIONS)
  assert.equal(flatSections.length, 1)
  assert.deepEqual(
    flattenSelectSections(flatSections).map(item => item.value),
    ['main', 'broken', 'feat', 'docs'],
  )

  const grouped: SelectSection[] = [
    { id: 'root', options: [{ value: 'space', label: '根目录' }] },
    {
      id: 'repo-a',
      label: 'alpha',
      options: [
        { value: 'a:main', label: 'main' },
        { value: 'a:dev', label: 'dev' },
      ],
    },
    { id: 'empty', label: 'empty', options: [] },
  ]
  const normalized = normalizeSelectSections(undefined, grouped)
  assert.equal(normalized.length, 2)
  assert.deepEqual(
    flattenSelectSections(normalized).map(item => item.value),
    ['space', 'a:main', 'a:dev'],
  )
})

void test('findSelectedIndex 与 initialActiveIndex 正确回退到首个可用项', () => {
  assert.equal(findSelectedIndex(SAMPLE_OPTIONS, 'feat'), 2)
  assert.equal(findSelectedIndex(SAMPLE_OPTIONS, 'missing'), -1)

  assert.equal(initialActiveIndex(SAMPLE_OPTIONS, 'feat'), 2)
  assert.equal(initialActiveIndex(SAMPLE_OPTIONS, 'broken'), 0)
  assert.equal(initialActiveIndex(SAMPLE_OPTIONS, 'missing'), 0)
  assert.equal(initialActiveIndex([{ value: 'x', label: 'x', disabled: true }], 'x'), -1)
})

void test('moveActiveIndex 跳过禁用项并在首尾循环', () => {
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, 0, 'next'), 2)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, 2, 'next'), 3)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, 3, 'next'), 0)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, 0, 'prev'), 3)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, 2, 'prev'), 0)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, 3, 'first'), 0)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, 0, 'last'), 3)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, -1, 'next'), 0)
  assert.equal(moveActiveIndex(SAMPLE_OPTIONS, -1, 'prev'), 3)
})

void test('computePopoverPlacement 空间充足时向下展开，贴底时向上翻转', () => {
  const below = computePopoverPlacement(
    { top: 120, bottom: 156, left: 260, right: 500, width: 240, height: 36 },
    { width: 1280, height: 800 },
  )
  assert.equal(below.side, 'bottom')
  assert.equal(below.top, 162)
  assert.equal(below.bottom, undefined)
  assert.equal(below.left, 260)
  assert.equal(below.width, 240)
  assert.equal(below.maxHeight, 300)

  const above = computePopoverPlacement(
    { top: 720, bottom: 756, left: 260, right: 500, width: 240, height: 36 },
    { width: 1280, height: 800 },
  )
  assert.equal(above.side, 'top')
  assert.equal(above.top, undefined)
  assert.equal(above.bottom, 86)
  assert.equal(above.maxHeight, 300)
})

void test('computePopoverPlacement 靠右边缘时自动向内收紧防溢出视口', () => {
  const clamped = computePopoverPlacement(
    { top: 100, bottom: 136, left: 900, right: 1010, width: 110, height: 36 },
    { width: 1024, height: 768 },
    { minWidth: 200 },
  )
  assert.equal(clamped.width, 200)
  assert.equal(clamped.left, 1024 - 12 - 200)
})
