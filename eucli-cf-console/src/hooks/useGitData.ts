import * as React from 'react'
import type { Call } from '../api/methods.ts'
import { toBackendError } from '../backend/errors.ts'
import type { BackendError } from '../backend/errors.ts'
import { useWindowActive } from '../shell/useWindowActive.ts'

export type GitData<T> = {
  data: T | undefined // 最近一次成功的数据
  error: BackendError | undefined
  loading: boolean // 尚无任何结果
  refresh: () => void // 立即重新取一次
}

/**
 * useGitVersion 按版本号长轮询一个目标。
 *
 * 服务器只在目标的 HEAD 或未提交改动真的变了时才推进版本号，因此这里返回的值一变，
 * 依赖它的数据就重新获取；没有变化时请求停在服务器上（最多 25 秒），既不空转也不延迟。
 * 目标为空、窗口不在前台或调用方禁用时完全不发请求，回到前台立即续上。
 */
export function useGitVersion(call: Call, space: string, target: string, enabled: boolean): number {
  const active = useWindowActive()
  const [version, setVersion] = React.useState(0)
  const key = space + '\u0000' + target

  // 换了目标就从 0 重新开始，避免把别的目标的版本号带过来。
  React.useEffect(() => {
    setVersion(0)
  }, [key])

  React.useEffect(() => {
    if (!enabled || !active) return
    let cancelled = false
    let since = 0
    let timer: ReturnType<typeof setTimeout> | null = null

    // tick 带一个短延迟，把一串密集的变化合并成一次重新获取。
    const tick = (delay: number) => {
      if (timer) clearTimeout(timer)
      timer = setTimeout(async () => {
        timer = null
        try {
          const result = await call('gitview.changes', { space, target, since })
          if (cancelled) return
          if (result.version !== since) {
            since = result.version
            setVersion(result.version)
          }
          tick(0)
        } catch {
          // 目标暂时不可看或连不上时退避重试，界面上的数据保持不变。
          if (!cancelled) tick(3000)
        }
      }, delay)
    }
    tick(0)

    return () => {
      cancelled = true
      if (timer) clearTimeout(timer)
    }
  }, [active, call, enabled, key, space, target])

  return version
}

/**
 * useGitData 取一份数据：key 变化或手动 refresh 时重新获取。
 *
 * 取不到时保留旧数据并给出错误，不把界面清空；key 里应包含所有影响结果的条件。
 */
export function useGitData<T>(fetch: () => Promise<T>, key: string, enabled = true): GitData<T> {
  const [data, setData] = React.useState<T | undefined>(undefined)
  const [error, setError] = React.useState<BackendError | undefined>(undefined)
  const [loading, setLoading] = React.useState(true)
  const [manual, setManual] = React.useState(0)

  const fetchRef = React.useRef(fetch)
  fetchRef.current = fetch

  React.useEffect(() => {
    if (!enabled) return
    let cancelled = false
    setLoading(true)
    void (async () => {
      try {
        const result = await fetchRef.current()
        if (cancelled) return
        setData(result)
        setError(undefined)
      } catch (failure) {
        if (cancelled) return
        setError(toBackendError(failure))
      } finally {
        if (!cancelled) setLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [enabled, key, manual])

  const refresh = React.useCallback(() => setManual(n => n + 1), [])
  return { data, error, loading, refresh }
}
