import assert from 'node:assert/strict'
import test from 'node:test'
import { createWindowActiveStore, evaluateWindowActive } from './windowActiveStore.ts'

const flushMicrotasks = () => new Promise<void>(resolve => setImmediate(resolve))

void test('evaluateWindowActive 在可见且未最小化时保持活跃（支持并排分屏失焦实时查看）', async () => {
  const base = {
    visibilityState: () => 'visible',
    isVisible: async () => true,
    isMinimized: async () => false,
    isFocused: async () => true,
  }
  assert.equal(await evaluateWindowActive(base), true)
  // 并排分屏时焦点在别的软件/游戏里，只要窗口可见未最小化就必须保持实时活跃。
  assert.equal(await evaluateWindowActive({ ...base, isFocused: async () => false }), true)
  assert.equal(await evaluateWindowActive({ ...base, visibilityState: () => 'hidden' }), false)
  assert.equal(await evaluateWindowActive({ ...base, isVisible: async () => false }), false)
  assert.equal(await evaluateWindowActive({ ...base, isMinimized: async () => true }), false)
})

void test('createWindowActiveStore 多订阅者共享同一份监听与定时源，全部退订后清理', async () => {
  let attachCount = 0
  let detachCount = 0
  let probeCount = 0
  const triggerRef: { current: (() => void) | null } = { current: null }
  let focused = true

  const store = createWindowActiveStore({
    attach: trigger => {
      attachCount += 1
      triggerRef.current = trigger
      return () => {
        detachCount += 1
        triggerRef.current = null
      }
    },
    probe: async () => {
      probeCount += 1
      return focused
    },
  })

  const notifications: number[] = []
  const unsubs: Array<() => void> = []
  for (let i = 0; i < 20; i += 1) {
    unsubs.push(store.subscribe(() => notifications.push(i)))
  }
  await flushMicrotasks()

  assert.equal(attachCount, 1)
  assert.equal(detachCount, 0)
  assert.equal(probeCount, 1)
  assert.equal(store.getSnapshot(), true)
  assert.equal(notifications.length, 0)

  // 失焦后只跑一次探测，通知全部 20 个订阅者。
  focused = false
  triggerRef.current?.()
  await flushMicrotasks()
  assert.equal(probeCount, 2)
  assert.equal(store.getSnapshot(), false)
  assert.equal(notifications.length, 20)

  // 状态未变时不重复通知。
  notifications.length = 0
  triggerRef.current?.()
  await flushMicrotasks()
  assert.equal(probeCount, 3)
  assert.equal(notifications.length, 0)

  // 退订前 19 个保持挂载；退订最后一个后立即清理。
  for (let i = 0; i < 19; i += 1) {
    unsubs[i]()
  }
  assert.equal(detachCount, 0)
  unsubs[19]()
  assert.equal(detachCount, 1)
})

void test('createWindowActiveStore 在途期间多次触发只补跑一次，避免并发堆积', async () => {
  const triggerRef: { current: (() => void) | null } = { current: null }
  let probeCount = 0
  let current = true
  const pending: Array<() => void> = []

  const store = createWindowActiveStore({
    attach: trigger => {
      triggerRef.current = trigger
      return () => {
        triggerRef.current = null
      }
    },
    probe: () => {
      probeCount += 1
      const snap = current
      return new Promise<boolean>(resolve => {
        pending.push(() => resolve(snap))
      })
    },
  })

  const unsub = store.subscribe(() => {})
  assert.equal(probeCount, 1)

  // 首次探测尚未返回时连续触发 5 次，只会合并成一次补跑。
  current = false
  for (let i = 0; i < 5; i += 1) {
    triggerRef.current?.()
  }
  assert.equal(probeCount, 1)

  pending.shift()?.()
  await flushMicrotasks()
  assert.equal(probeCount, 2)
  assert.equal(store.getSnapshot(), true)

  pending.shift()?.()
  await flushMicrotasks()
  assert.equal(probeCount, 2)
  assert.equal(store.getSnapshot(), false)

  unsub()
})

void test('createWindowActiveStore 探测失败回退为活跃并只告警一次', async () => {
  const triggerRef: { current: (() => void) | null } = { current: null }
  let shouldThrow = false
  let warnCount = 0

  const store = createWindowActiveStore({
    attach: trigger => {
      triggerRef.current = trigger
      return () => {
        triggerRef.current = null
      }
    },
    probe: async () => {
      if (shouldThrow) throw new Error('boom')
      return false
    },
    onError: () => {
      warnCount += 1
    },
  })

  const unsub = store.subscribe(() => {})
  await flushMicrotasks()
  assert.equal(store.getSnapshot(), false)

  shouldThrow = true
  triggerRef.current?.()
  await flushMicrotasks()
  assert.equal(store.getSnapshot(), true)
  assert.equal(warnCount, 1)

  triggerRef.current?.()
  await flushMicrotasks()
  assert.equal(warnCount, 1)

  unsub()
})
