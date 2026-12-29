import * as React from 'react'
import { Button } from './Button.tsx'
import type { ButtonProps } from './Button.tsx'
import { useToast } from './Toast.tsx'

export type AsyncButtonProps = Omit<ButtonProps, 'onClick' | 'busy'> & {
  onRun: () => Promise<void>
}

/** AsyncButton 点击后自己进入忙碌状态，失败交给提示条显示。 */
export function AsyncButton(props: AsyncButtonProps): JSX.Element {
  const { onRun, children, ...rest } = props
  const [busy, setBusy] = React.useState(false)
  const toast = useToast()
  const mounted = React.useRef(true)

  React.useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
    }
  }, [])

  const run = React.useCallback(async () => {
    setBusy(true)
    try {
      await onRun()
    } catch (error) {
      toast.error(error)
    } finally {
      if (mounted.current) setBusy(false)
    }
  }, [onRun, toast])

  return (
    <Button {...rest} busy={busy} onClick={() => void run()}>
      {children}
    </Button>
  )
}
