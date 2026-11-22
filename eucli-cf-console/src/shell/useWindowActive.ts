import * as React from 'react'
import { getCurrentWindow } from '@tauri-apps/api/window'

/** 每 2 秒重判一次：覆盖被 fast-window 直接隐藏而没有焦点事件的情况。 */
const RECHECK_MS = 2_000

async function isActive(): Promise<boolean> {
  if (document.visibilityState !== 'visible') return false
  const win = getCurrentWindow()
  if (!(await win.isVisible())) return false
  return !(await win.isMinimized())
}

/** useWindowActive 返回窗口当前是否在前台可见：document 可见、窗口可见、窗口未最小化三者同时成立。 */
export function useWindowActive(): boolean {
  const [active, setActive] = React.useState(true)
  const warned = React.useRef(false)

  React.useEffect(() => {
    let cancelled = false
    let win: ReturnType<typeof getCurrentWindow> | null = null

    const check = async () => {
      try {
        const next = await isActive()
        if (!cancelled) setActive(next)
      } catch (error) {
        if (!cancelled) {
          setActive(true)
          if (!warned.current) {
            warned.current = true
            console.warn('判断窗口是否在前台失败，按在前台处理：', error)
          }
        }
      }
    }

    void check()
    const timer = window.setInterval(() => void check(), RECHECK_MS)
    const onVisibility = () => void check()
    document.addEventListener('visibilitychange', onVisibility)

    let unlistenFocus: (() => void) | null = null
    let unlistenResize: (() => void) | null = null
    void (async () => {
      try {
        win = getCurrentWindow()
        const [offFocus, offResize] = await Promise.all([
          win.onFocusChanged(() => void check()),
          win.onResized(() => void check()),
        ])
        if (cancelled) {
          offFocus()
          offResize()
        } else {
          unlistenFocus = offFocus
          unlistenResize = offResize
        }
      } catch (error) {
        if (!cancelled && !warned.current) {
          warned.current = true
          console.warn('订阅窗口事件失败，只在可见性变化与定时检查时判定：', error)
        }
      }
    })()

    return () => {
      cancelled = true
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisibility)
      unlistenFocus?.()
      unlistenResize?.()
    }
  }, [])

  return active
}
