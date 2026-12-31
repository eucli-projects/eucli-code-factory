import test from 'node:test'
import fc from 'fast-check'
import {
  computePopoverPlacement,
  initialActiveIndex,
  moveActiveIndex,
  type SelectOption,
} from './selectModel.ts'

const SEED = 20261231
const OPTIONS = { seed: SEED, numRuns: 200 }

const optionArb: fc.Arbitrary<SelectOption> = fc.record({
  value: fc.string({ minLength: 1, maxLength: 12 }),
  label: fc.string({ minLength: 1, maxLength: 20 }),
  disabled: fc.boolean(),
})

void test('属性：moveActiveIndex 永远不落到禁用项，连续前进完整周期回到原点', () => {
  fc.assert(
    fc.property(
      fc.array(optionArb, { minLength: 0, maxLength: 24 }),
      fc.integer({ min: -1, max: 30 }),
      fc.constantFrom<'next' | 'prev' | 'first' | 'last'>('next', 'prev', 'first', 'last'),
      (list, current, dir) => {
        const enabledIndices = list.map((item, i) => (item.disabled ? -1 : i)).filter(i => i >= 0)
        const next = moveActiveIndex(list, current, dir)
        if (enabledIndices.length === 0) return next === -1
        if (next < 0 || next >= list.length || list[next].disabled) return false

        // 从首个可用项连续按 next 步进 enabledIndices.length 次必回到原点。
        let cursor = enabledIndices[0]
        for (let step = 0; step < enabledIndices.length; step += 1) {
          cursor = moveActiveIndex(list, cursor, 'next')
          if (cursor < 0 || list[cursor].disabled) return false
        }
        return cursor === enabledIndices[0]
      },
    ),
    OPTIONS,
  )
})

void test('属性：initialActiveIndex 永远返回 -1 或指向可用项', () => {
  fc.assert(
    fc.property(
      fc.array(optionArb, { minLength: 0, maxLength: 20 }),
      fc.string({ maxLength: 12 }),
      (list, value) => {
        const idx = initialActiveIndex(list, value)
        const hasEnabled = list.some(item => !item.disabled)
        if (!hasEnabled) return idx === -1
        return idx >= 0 && idx < list.length && !list[idx].disabled
      },
    ),
    OPTIONS,
  )
})

void test('属性：computePopoverPlacement 在任意视口与触发器位置下不越界且不遮挡触发器', () => {
  const viewportArb = fc.record({
    width: fc.integer({ min: 320, max: 2560 }),
    height: fc.integer({ min: 260, max: 1600 }),
  })
  fc.assert(
    fc.property(
      viewportArb,
      fc.double({ min: 0, max: 1, noNaN: true }),
      fc.double({ min: 0, max: 1, noNaN: true }),
      fc.integer({ min: 80, max: 420 }),
      fc.integer({ min: 28, max: 48 }),
      (viewport, xRatio, yRatio, width, height) => {
        const maxX = Math.max(0, viewport.width - width)
        const maxY = Math.max(0, viewport.height - height)
        const left = Math.round(maxX * xRatio)
        const top = Math.round(maxY * yRatio)
        const trigger = {
          top,
          bottom: top + height,
          left,
          right: left + width,
          width,
          height,
        }
        const placement = computePopoverPlacement(trigger, viewport)
        if (placement.maxHeight <= 0 || placement.maxHeight > 300) return false
        if (placement.left < 12) return false
        if (placement.left + placement.width > viewport.width - 12 + 0.01) return false
        if (placement.side === 'bottom') {
          return placement.top !== undefined && placement.bottom === undefined && placement.top >= trigger.bottom
        }
        return (
          placement.bottom !== undefined &&
          placement.top === undefined &&
          viewport.height - placement.bottom <= trigger.top
        )
      },
    ),
    OPTIONS,
  )
})
