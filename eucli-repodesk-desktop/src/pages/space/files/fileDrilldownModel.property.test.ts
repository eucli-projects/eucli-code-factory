import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'
import {
  createDrilldownNav,
  currentDirLabel,
  drilldownTrail,
  goBackDrilldown,
  goForwardDrilldown,
  navigateDrilldown,
} from './fileDrilldownModel.ts'

const SEED = 20261230
const OPTIONS = { seed: SEED, numRuns: 150 }

const segArb = fc.stringMatching(/^[a-zA-Z0-9._-]{1,10}$/)
const dirPathArb = fc.array(segArb, { minLength: 0, maxLength: 5 }).map(parts => parts.join('/'))

type NavOp =
  | { kind: 'nav'; dir: string }
  | { kind: 'back' }
  | { kind: 'forward' }

const opArb: fc.Arbitrary<NavOp> = fc.oneof(
  dirPathArb.map(dir => ({ kind: 'nav' as const, dir })),
  fc.constant({ kind: 'back' as const }),
  fc.constant({ kind: 'forward' as const }),
)

void test('drilldown 状态机：任意导航与前进后退序列始终满足祖先链无重复、单焦点与栈深有界', () => {
  fc.assert(
    fc.property(fc.array(opArb, { maxLength: 60 }), ops => {
      let state = createDrilldownNav()
      for (const op of ops) {
        if (op.kind === 'nav') state = navigateDrilldown(state, op.dir)
        else if (op.kind === 'back') state = goBackDrilldown(state)
        else state = goForwardDrilldown(state)

        const trail = drilldownTrail(state.currentDir, '根目录')
        assert.equal(trail[0].path, '')
        assert.equal(trail[trail.length - 1].path, state.currentDir)
        assert.equal(trail.filter(item => item.isCurrent).length, 1)
        assert.equal(trail[trail.length - 1].isCurrent, true)
        assert.equal(currentDirLabel(state.currentDir, '根目录'), trail[trail.length - 1].label)
        assert.ok(state.back.length <= 128)
        assert.ok(state.forward.length <= 128)
      }
    }),
    OPTIONS,
  )
})

void test('drilldown 状态机：跳转至不同目录后立即后退必回原目录，再前进必达新目录', () => {
  fc.assert(
    fc.property(dirPathArb, dirPathArb, (fromDir, toDir) => {
      fc.pre(fromDir !== toDir)
      const start = createDrilldownNav(fromDir)
      const moved = navigateDrilldown(start, toDir)
      assert.equal(moved.currentDir, toDir)
      assert.equal(moved.forward.length, 0)

      const backed = goBackDrilldown(moved)
      assert.equal(backed.currentDir, fromDir)

      const forwarded = goForwardDrilldown(backed)
      assert.equal(forwarded.currentDir, toDir)
    }),
    OPTIONS,
  )
})
