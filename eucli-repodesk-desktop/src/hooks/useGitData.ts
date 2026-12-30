import * as React from 'react'
import type { Call } from '../api/methods.ts'
import type { FileScope } from '../api/types.ts'
import { toBackendError } from '../backend/errors.ts'
import type { BackendError } from '../backend/errors.ts'
import { useWindowActive } from '../shell/useWindowActive.ts'

export type GitData<T> = {
  data: T | undefined // 最近一次成功的数据
  error: BackendError | undefined
  loading: boolean // 尚无任何结果
  refresh: () => void // 立即重新取一次
  mutate: (next: T) => void // 就地同步最新服务端权威快照（避免保存后短暂闪烁回旧值）
}

/**
 * useChangeVersion 通用的按需长轮询版本号钩子：
 * 仅在 enabled 且窗口处于前台时向服务端挂起长轮询；离开页面或窗口失焦立即停止，零闲置请求。
 */
function useChangeVersion(
  poll: (since: number) => Promise<{ version: number }>,
  key: string,
  enabled: boolean,
  onChanged?: (version: number) => void,
): number {
  const active = useWindowActive()
  const [version, setVersion] = React.useState(0)
  const pollRef = React.useRef(poll)
  pollRef.current = poll
  const onChangedRef = React.useRef(onChanged)
  onChangedRef.current = onChanged

  // 换了监听目标就从 0 重新开始，避免把别的目标的版本号带过来。
  React.useEffect(() => {
    setVersion(0)
  }, [key])

  React.useEffect(() => {
    if (!enabled || !active) return
    let cancelled = false
    let since = 0
    let timer: ReturnType<typeof setTimeout> | null = null

    const tick = (delay: number) => {
      if (timer) clearTimeout(timer)
      timer = setTimeout(async () => {
        timer = null
        try {
          const result = await pollRef.current(since)
          if (cancelled) return
          if (result.version !== since) {
            const hadBaseline = since > 0
            since = result.version
            setVersion(result.version)
            if (hadBaseline) onChangedRef.current?.(result.version)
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
  }, [active, enabled, key])

  return version
}

/**
 * useGitVersion 按版本号长轮询一个 Git 目标（HEAD 或未提交改动变化时推进版本号）。
 */
export function useGitVersion(
  call: Call,
  space: string,
  repo: string | undefined,
  target: string,
  enabled: boolean,
): number {
  return useChangeVersion(
    since => call('gitview.changes', { space, repo, target, since }),
    `git:${space}\u0000${repo ?? ''}\u0000${target}`,
    enabled,
  )
}

/**
 * useFileVersion 按需监听当前正在浏览的实时磁盘目录；文件增删改时推进版本号并触发原地刷新回调。
 */
export function useFileVersion(
  call: Call,
  space: string,
  repo: string | undefined,
  scope: FileScope,
  target: string | undefined,
  enabled: boolean,
  onChanged?: (version: number) => void,
): number {
  return useChangeVersion(
    since =>
      call('files.changes', {
        space,
        repo: scope === 'target' ? repo : undefined,
        scope,
        target,
        since,
      }),
    `files:${space}\u0000${scope === 'target' ? (repo ?? '') : ''}\u0000${scope}\u0000${target ?? ''}`,
    enabled,
    onChanged,
  )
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
  const mutate = React.useCallback((next: T) => {
    setData(next)
    setError(undefined)
  }, [])
  return { data, error, loading, refresh, mutate }
}
