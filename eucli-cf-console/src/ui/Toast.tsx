import * as React from 'react'
import { explainError, toBackendError } from '../backend/errors.ts'

type ToastTone = 'success' | 'info' | 'error'

type ToastItem = {
  id: number
  tone: ToastTone
  title: string
  detail?: string
}

export type ToastApi = {
  success: (title: string, detail?: string) => void
  info: (title: string, detail?: string) => void
  error: (err: unknown, title?: string) => void
}

const AUTO_HIDE_MS = 5_000
const MAX_ITEMS = 5

const ToastContext = React.createContext<ToastApi | null>(null)

/** ToastProvider 在右下角堆叠提示条。 */
export function ToastProvider(props: { children: React.ReactNode }): JSX.Element {
  const [items, setItems] = React.useState<ToastItem[]>([])
  const nextId = React.useRef(1)
  const timers = React.useRef(new Map<number, ReturnType<typeof setTimeout>>())

  React.useEffect(() => {
    const pending = timers.current
    return () => {
      for (const timer of pending.values()) clearTimeout(timer)
      pending.clear()
    }
  }, [])

  const dismiss = React.useCallback((id: number) => {
    const timer = timers.current.get(id)
    if (timer) {
      clearTimeout(timer)
      timers.current.delete(id)
    }
    setItems(current => current.filter(item => item.id !== id))
  }, [])

  const push = React.useCallback(
    (tone: ToastTone, title: string, detail?: string) => {
      const id = nextId.current++
      setItems(current => {
        const next = [...current, { id, tone, title, detail }]
        const dropped = next.slice(0, Math.max(0, next.length - MAX_ITEMS))
        for (const item of dropped) {
          const timer = timers.current.get(item.id)
          if (timer) {
            clearTimeout(timer)
            timers.current.delete(item.id)
          }
        }
        return next.slice(-MAX_ITEMS)
      })
      if (tone !== 'error') {
        timers.current.set(id, setTimeout(() => dismiss(id), AUTO_HIDE_MS))
      }
    },
    [dismiss],
  )

  const api = React.useMemo<ToastApi>(
    () => ({
      success: (title, detail) => push('success', title, detail),
      info: (title, detail) => push('info', title, detail),
      error: (err, title) => {
        const info = explainError(toBackendError(err))
        push('error', title ?? info.title, info.detail)
      },
    }),
    [push],
  )

  return (
    <ToastContext.Provider value={api}>
      {props.children}
      <div className="cc-toasts" aria-live="polite">
        {items.map(item => (
          <div key={item.id} className={`cc-toast cc-toast--${item.tone}`} role={item.tone === 'error' ? 'alert' : 'status'}>
            <div className="cc-toast__body">
              <strong className="cc-toast__title">{item.title}</strong>
              {item.detail ? <span className="cc-toast__detail">{item.detail}</span> : null}
            </div>
            <button type="button" className="cc-toast__close" aria-label="关闭" onClick={() => dismiss(item.id)}>
              ×
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

/** useToast 返回提示条的三个入口。 */
export function useToast(): ToastApi {
  const value = React.useContext(ToastContext)
  if (!value) throw new Error('useToast 必须在 ToastProvider 内使用')
  return value
}
