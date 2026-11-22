import * as React from 'react'
import { Button } from './Button.tsx'
import { Dialog } from './Dialog.tsx'

export type ConfirmOptions = {
  title: string
  message: React.ReactNode
  confirmLabel?: string
  danger?: boolean
}

type Pending = ConfirmOptions & { resolve: (ok: boolean) => void }

type ConfirmContextValue = (options: ConfirmOptions) => Promise<boolean>

const ConfirmContext = React.createContext<ConfirmContextValue | null>(null)

/** ConfirmProvider 提供二次确认对话框。 */
export function ConfirmProvider(props: { children: React.ReactNode }): JSX.Element {
  const [pending, setPending] = React.useState<Pending | null>(null)

  const confirm = React.useCallback<ConfirmContextValue>(
    options => new Promise<boolean>(resolve => setPending({ ...options, resolve })),
    [],
  )

  const settle = React.useCallback((ok: boolean) => {
    setPending(current => {
      current?.resolve(ok)
      return null
    })
  }, [])

  return (
    <ConfirmContext.Provider value={confirm}>
      {props.children}
      {pending ? (
        <Dialog
          title={pending.title}
          onClose={() => settle(false)}
          footer={
            <>
              <Button variant="secondary" onClick={() => settle(false)}>
                取消
              </Button>
              <Button
                variant={pending.danger ? 'danger' : 'primary'}
                onClick={() => settle(true)}
              >
                {pending.confirmLabel ?? '确定'}
              </Button>
            </>
          }
        >
          <div className="cc-confirm__message">{pending.message}</div>
        </Dialog>
      ) : null}
    </ConfirmContext.Provider>
  )
}

/** useConfirm 返回 confirm：确认得到 true，取消得到 false。 */
export function useConfirm(): ConfirmContextValue {
  const value = React.useContext(ConfirmContext)
  if (!value) throw new Error('useConfirm 必须在 ConfirmProvider 内使用')
  return value
}
