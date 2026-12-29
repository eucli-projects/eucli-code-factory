import * as React from 'react'
import { getCurrentWindow } from '@tauri-apps/api/window'
import { createWindowActiveStore, evaluateWindowActive } from './windowActiveStore.ts'

/** 每 2 秒重判一次：覆盖被 fast-window 直接隐藏而没有焦点事件的情况。 */
const RECHECK_MS = 2_000

function probeCurrentWindow(): Promise<boolean> {
  const win = getCurrentWindow()
  return evaluateWindowActive({
    visibilityState: () => document.visibilityState,
    isVisible: () => win.isVisible(),
    isMinimized: () => win.isMinimized(),
  })
}

function attachWindowListeners(trigger: () => void): () => void {
  let cancelled = false
  let warned = false
  let unlistenFocus: (() => void) | null = null
  let unlistenResize: (() => void) | null = null

  const timer = window.setInterval(trigger, RECHECK_MS)
  document.addEventListener('visibilitychange', trigger)
  window.addEventListener('focus', trigger)
  window.addEventListener('blur', trigger)

  void (async () => {
    try {
      const win = getCurrentWindow()
      const [offFocus, offResize] = await Promise.all([
        win.onFocusChanged(() => trigger()),
        win.onResized(() => trigger()),
      ])
      if (cancelled) {
        offFocus()
        offResize()
      } else {
        unlistenFocus = offFocus
        unlistenResize = offResize
      }
    } catch (error) {
      if (!cancelled && !warned) {
        warned = true
        console.warn('订阅窗口事件失败，只在可见性变化、焦点事件与定时检查时判定：', error)
      }
    }
  })()

  return () => {
    cancelled = true
    window.clearInterval(timer)
    document.removeEventListener('visibilitychange', trigger)
    window.removeEventListener('focus', trigger)
    window.removeEventListener('blur', trigger)
    unlistenFocus?.()
    unlistenResize?.()
  }
}

const windowActiveStore = createWindowActiveStore({
  attach: attachWindowListeners,
  probe: probeCurrentWindow,
  onError: error => {
    console.warn('判断窗口是否在前台失败，按在前台处理：', error)
  },
})

/**
 * useWindowActive 返回窗口当前是否对用户可见（未隐藏且未最小化）：
 * 支持并排分屏查看时保持实时监听与刷新，最小化或被宿主隐藏时自动暂停。
 * 所有调用方共享同一份窗口事件监听与定时器。
 */
export function useWindowActive(): boolean {
  return React.useSyncExternalStore(windowActiveStore.subscribe, windowActiveStore.getSnapshot)
}
