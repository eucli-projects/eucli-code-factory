import * as React from 'react'
import type { Call, MethodName, Methods } from '../api/methods.ts'
import type { DirectClient, MediaUrlParams } from './directClient.ts'
import { createDirectClient } from './directClient.ts'
import type { BackendError } from './errors.ts'
import { toBackendError } from './errors.ts'
import { shell } from '../shell/shell.ts'

export type MediaUrlBuilder = (params: MediaUrlParams) => string

export type BackendState =
  | { phase: 'starting' }
  | { phase: 'ready'; call: Call; mediaUrl: MediaUrlBuilder }
  | { phase: 'failed'; error: BackendError }

type BackendContextValue = BackendState & { restart: () => Promise<void> }

const BackendContext = React.createContext<BackendContextValue | null>(null)

/** BackendProvider 负责本机后台小进程连接的整个生命周期。 */
export function BackendProvider(props: { children: React.ReactNode }): JSX.Element {
  const [state, setState] = React.useState<BackendState>({ phase: 'starting' })
  const clientRef = React.useRef<DirectClient | null>(null)
  const mountedRef = React.useRef(true)

  React.useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
      clientRef.current?.close()
      clientRef.current = null
    }
  }, [])

  const attach = React.useCallback(async () => {
    const client = await createDirectClient()
    clientRef.current = client
    const call = (<M extends MethodName>(method: M, params: Methods[M]['params']) =>
      client.request<Methods[M]['result']>(method, params).catch(error => {
        throw toBackendError(error)
      })) as Call
    return { phase: 'ready', call, mediaUrl: client.mediaUrl } as BackendState
  }, [])

  React.useEffect(() => {
    void (async () => {
      try {
        const next = await attach()
        if (mountedRef.current) setState(next)
      } catch (error) {
        if (mountedRef.current) setState({ phase: 'failed', error: toBackendError(error) })
      }
    })()
  }, [attach])

  const restart = React.useCallback(async () => {
    clientRef.current?.close()
    clientRef.current = null
    setState({ phase: 'starting' })
    try {
      await shell.restartBackend()
      const next = await attach()
      if (mountedRef.current) setState(next)
    } catch (error) {
      if (mountedRef.current) setState({ phase: 'failed', error: toBackendError(error) })
      throw toBackendError(error)
    }
  }, [attach])

  const value = React.useMemo<BackendContextValue>(() => ({ ...state, restart }), [state, restart])

  return <BackendContext.Provider value={value}>{props.children}</BackendContext.Provider>
}

export function useBackend(): BackendState & { restart: () => Promise<void> } {
  const value = React.useContext(BackendContext)
  if (!value) throw new Error('useBackend 必须在 BackendProvider 内使用')
  return value
}

/** useCall 只能在 phase 为 ready 的子树里用。 */
export function useCall(): Call {
  const value = React.useContext(BackendContext)
  if (!value || value.phase !== 'ready') throw new Error('后台尚未就绪')
  return value.call
}

/** useMediaUrl 构造带当前会话令牌的本机媒体流地址，供图片与视频原生预览复用。 */
export function useMediaUrl(): MediaUrlBuilder {
  const value = React.useContext(BackendContext)
  if (!value || value.phase !== 'ready') throw new Error('后台尚未就绪')
  return value.mediaUrl
}
