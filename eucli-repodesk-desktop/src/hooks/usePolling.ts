import * as React from 'react'
import type { BackendError } from '../backend/errors.ts'
import { toBackendError } from '../backend/errors.ts'
import { useWindowActive } from '../shell/useWindowActive.ts'

/** 各页面的低频轮询间隔（毫秒）：总览与详情页不再高频扫盘，实时更新交由按需文件监听驱动。 */
export const POLL = {
  connection: 15_000,
  overview: 60_000,
  space: 30_000,
  tasks: 10_000,
  feedback: 15_000,
  gitStatus: 15_000,
} as const

export type Polled<T> = {
  data: T | undefined // 最近一次成功的数据
  error: BackendError | undefined // 最近一次的错误；成功后清空
  loading: boolean // 尚无任何结果（首次请求进行中）
  refresh: () => void // 立即再请求一次
}

/**
 * usePolling 按间隔重复执行 fetcher。
 *
 * key 变化时丢弃旧数据并立即请求；窗口不在前台时暂停，回到前台或收到 refreshSignal 时原地刷新；同一时刻最多一个请求在途。
 */
export function usePolling<T>(
  fetcher: () => Promise<T>,
  intervalMs: number,
  key: string,
  refreshSignal = 0,
): Polled<T> {
  const active = useWindowActive()

  const [data, setData] = React.useState<T | undefined>(undefined)
  const [error, setError] = React.useState<BackendError | undefined>(undefined)
  const [loading, setLoading] = React.useState(true)

  // 以下都是「调度状态」，只由回调读写，不参与渲染。
  const stateRef = React.useRef({
    fetcher,
    intervalMs,
    active,
    generation: 0, // key 变化或卸载时自增，用于丢弃旧结果
    inFlight: false,
    again: false, // 有请求在途时被要求再跑一次
    timer: null as ReturnType<typeof setTimeout> | null,
  })
  stateRef.current.fetcher = fetcher
  stateRef.current.intervalMs = intervalMs
  stateRef.current.active = active

  const runRef = React.useRef<() => void>(() => {})

  React.useEffect(() => {
    const state = stateRef.current

    const clearTimer = () => {
      if (state.timer !== null) {
        clearTimeout(state.timer)
        state.timer = null
      }
    }

    // 计时从上一次请求结束后开始，保证不重叠。
    const schedule = () => {
      clearTimer()
      if (!state.active) return
      state.timer = setTimeout(() => {
        state.timer = null
        runRef.current()
      }, state.intervalMs)
    }

    const run = () => {
      if (state.inFlight) {
        state.again = true
        return
      }
      state.inFlight = true
      const seq = state.generation
      void (async () => {
        try {
          const result = await state.fetcher()
          if (state.generation === seq) {
            setData(result)
            setError(undefined)
            setLoading(false)
          }
        } catch (failure) {
          if (state.generation === seq) {
            setError(toBackendError(failure))
            setLoading(false)
          }
        } finally {
          state.inFlight = false
          // 在途期间被要求再跑（含 key 切换）时，无论本次结果是否已作废都要补跑，否则新 key 永远等不到请求。
          if (state.again) {
            state.again = false
            void runRef.current()
          } else if (state.generation === seq) {
            schedule()
          }
        }
      })()
    }

    runRef.current = run
    return clearTimer
  }, [])

  // key 变化：丢弃旧数据与错误、立即请求；旧请求的结果由 generation 丢弃。
  React.useEffect(() => {
    const state = stateRef.current
    state.generation += 1
    state.again = false
    setData(undefined)
    setError(undefined)
    setLoading(true)
    runRef.current()
  }, [key])

  // 回到前台或收到手动刷新信号时立即原地请求一次；离开前台停止计时。
  const wasActive = React.useRef(active)
  const prevSignal = React.useRef(refreshSignal)
  React.useEffect(() => {
    const state = stateRef.current
    const resumed = active && !wasActive.current
    const signaled = refreshSignal !== prevSignal.current
    wasActive.current = active
    prevSignal.current = refreshSignal
    if (!active) {
      if (state.timer !== null) {
        clearTimeout(state.timer)
        state.timer = null
      }
      return
    }
    if (resumed || signaled) runRef.current()
  }, [active, refreshSignal])

  const refresh = React.useCallback(() => {
    runRef.current()
  }, [])

  return { data, error, loading, refresh }
}
