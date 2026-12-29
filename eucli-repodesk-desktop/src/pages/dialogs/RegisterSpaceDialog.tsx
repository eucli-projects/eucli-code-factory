import * as React from 'react'
import { useCall } from '../../backend/BackendProvider.tsx'
import { spaceKindLabel, spaceName } from '../../format.ts'
import { shell } from '../../shell/shell.ts'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type RegisterSpaceDialogProps = {
  onClose: () => void
  onRegistered: () => void
}

/** RegisterSpaceDialog 登记磁盘上已有的 xxx-dev-space 目录或普通本地 Git 仓库。 */
export function RegisterSpaceDialog(props: RegisterSpaceDialogProps): JSX.Element {
  const { onClose, onRegistered } = props
  const call = useCall()
  const toast = useToast()
  const [path, setPath] = React.useState('')

  const pickPath = React.useCallback(async () => {
    const picked = await shell.pickFolder('选择 xxx-dev-space 目录或本地 Git 仓库')
    if (picked) setPath(picked)
  }, [])

  const submit = React.useCallback(async () => {
    const reg = await call('spaces.register', { path: path.trim() })
    toast.success(`已登记 ${spaceName(reg.root)}（${spaceKindLabel(reg.kind)}）`)
    onRegistered()
    onClose()
  }, [call, onClose, onRegistered, path, toast])

  return (
    <Dialog
      title="登记仓库 / 空间"
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <AsyncButton variant="primary" onRun={submit} disabled={!path.trim()}>
            登记
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <div className="cc-field">
          <span className="cc-field__label">目录路径</span>
          <div className="cc-field__row">
            <input
              id="cc-register-path"
              className="cc-field__input"
              placeholder="选择或粘贴 xxx-dev-space 目录或本地 Git 仓库绝对路径"
              value={path}
              onChange={event => setPath(event.target.value)}
            />
            <AsyncButton onRun={pickPath}>选择目录</AsyncButton>
          </div>
          <p className="cc-muted">支持直接识别 xxx-dev-space 多分支布局与普通本地 Git 仓库，不在目录中写入配置文件。</p>
        </div>
      </div>
    </Dialog>
  )
}
