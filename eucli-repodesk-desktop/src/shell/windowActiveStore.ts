export type WindowActiveProbes = {
  visibilityState: () => string
  isVisible: () => Promise<boolean>
  isMinimized: () => Promise<boolean>
  isFocused?: () => Promise<boolean>
}

export type WindowActiveDriver = {
  /** 注册共享的窗口状态监听与定时检查，返回清理函数。 */
  attach: (trigger: () => void) => () => void
  /** 执行一次窗口活跃判定。 */
  probe: () => Promise<boolean>
  /** 首次判定失败时调用。 */
  onError?: (error: unknown) => void
}

export type WindowActiveStore = {
  subscribe: (listener: () => void) => () => void
  getSnapshot: () => boolean
}

/**
 * evaluateWindowActive 判断窗口当前是否对用户可见：
 * document 可见、窗口可见、窗口未最小化三者同时成立即视为活跃（并排分屏失焦时照常保持实时更新；
 * 仅在最小化或被宿主隐藏到后台时暂停监听与轮询）。
 */
export async function evaluateWindowActive(probes: WindowActiveProbes): Promise<boolean> {
  if (probes.visibilityState() !== 'visible') return false
  if (!(await probes.isVisible())) return false
  if (await probes.isMinimized()) return false
  return true
}

/**
 * createWindowActiveStore 维护全窗口共享的活跃状态订阅源：
 * 无论页面上挂载多少个 usePolling，始终只维护一份监听器与定时器，并在同一时刻最多进行一次判定。
 */
export function createWindowActiveStore(driver: WindowActiveDriver): WindowActiveStore {
  let active = true
  const listeners = new Set<() => void>()
  let detach: (() => void) | null = null
  let checking = false
  let recheck = false
  let warned = false
  let generation = 0

  const setActive = (next: boolean) => {
    if (next === active) return
    active = next
    for (const listener of listeners) {
      listener()
    }
  }

  const trigger = () => {
    if (listeners.size === 0) return
    if (checking) {
      recheck = true
      return
    }
    checking = true
    const seq = generation
    void (async () => {
      try {
        const next = await driver.probe()
        if (generation === seq && listeners.size > 0) {
          setActive(next)
        }
      } catch (error) {
        if (generation === seq && listeners.size > 0) {
          setActive(true)
          if (!warned) {
            warned = true
            driver.onError?.(error)
          }
        }
      } finally {
        checking = false
        if (recheck && generation === seq && listeners.size > 0) {
          recheck = false
          trigger()
        } else {
          recheck = false
        }
      }
    })()
  }

  const subscribe = (listener: () => void) => {
    listeners.add(listener)
    if (listeners.size === 1) {
      generation += 1
      detach = driver.attach(trigger)
      trigger()
    }
    return () => {
      listeners.delete(listener)
      if (listeners.size === 0) {
        generation += 1
        recheck = false
        detach?.()
        detach = null
      }
    }
  }

  const getSnapshot = () => active

  return { subscribe, getSnapshot }
}
