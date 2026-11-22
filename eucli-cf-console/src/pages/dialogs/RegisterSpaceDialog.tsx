import * as React from 'react'
import { useCall } from '../../backend/BackendProvider.tsx'
import { spaceName } from '../../format.ts'
import { shell } from '../../shell/shell.ts'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type RegisterSpaceDialogProps = {
  onClose: () => void
  onRegistered: () => void
}

/** RegisterSpaceDialog 登记磁盘上已有的开发空间。 */
export function RegisterSpaceDialog(props: RegisterSpaceDialogProps): JSX.Element {
  const { onClose, onRegistered } = props
  const call = useCall()
  const toast = useToast()
  const [path, setPath] = React.useState('')

  const pickPath = React.useCallback(async () => {
    const picked = await shell.pickFolder('选择已有的开发空间目录')
    if (picked) setPath(picked)
  }, [])

  const submit = React.useCallback(async () => {
    const reg = await call('spaces.register', { path })
    toast.success(`已登记 ${spaceName(reg.root)}`)
    onRegistered()
    onClose()
  }, [call, onClose, onRegistered, path, toast])

  return (
    <Dialog
      title="登记已有空间"
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <AsyncButton variant="primary" onRun={submit} disabled={!path}>
            登记
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <div className="cc-field">
          <span className="cc-field__label">开发空间目录</span>
          <div className="cc-field__row">
            <input id="cc-register-path" className="cc-field__input" value={path} readOnly />
            <AsyncButton onRun={pickPath}>选择目录</AsyncButton>
          </div>
        </div>
      </div>
    </Dialog>
  )
}
