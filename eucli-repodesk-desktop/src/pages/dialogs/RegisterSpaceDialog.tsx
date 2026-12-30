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

/** RegisterSpaceDialog 登记磁盘上任意本地 Git 仓库、包含多个子仓库的目录或普通本地文件夹。 */
export function RegisterSpaceDialog(props: RegisterSpaceDialogProps): JSX.Element {
  const { onClose, onRegistered } = props
  const call = useCall()
  const toast = useToast()
  const [path, setPath] = React.useState('')

  const pickPath = React.useCallback(async () => {
    const picked = await shell.pickFolder('选择 Git 仓库、多仓库目录或普通本地文件夹')
    if (picked) setPath(picked)
  }, [])

  const submit = React.useCallback(async () => {
    const reg = await call('spaces.register', { path: path.trim() })
    toast.success(`已登记 ${spaceName(reg.root)}（${spaceKindLabel(reg.kind, reg.repoCount)}）`)
    onRegistered()
    onClose()
  }, [call, onClose, onRegistered, path, toast])

  return (
    <Dialog
      title="登记仓库 / 目录"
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
              placeholder="选择或粘贴本地 Git 仓库、多仓库目录或普通文件夹绝对路径"
              value={path}
              onChange={event => setPath(event.target.value)}
            />
            <AsyncButton onRun={pickPath}>选择目录</AsyncButton>
          </div>
          <p className="cc-muted">自动扫描目录下的全部独立 Git 仓库（关联工作树自动归并），普通非 Git 目录亦可登记浏览文件，不在目录中写入配置文件。</p>
        </div>
      </div>
    </Dialog>
  )
}
