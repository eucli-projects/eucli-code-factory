import * as React from 'react'
import { useCall } from '../../backend/BackendProvider.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { TextField } from '../../ui/Field.tsx'
import { useToast } from '../../ui/Toast.tsx'
import { formatPorts } from '../branchRules.ts'

export type OpenBranchDialogProps = {
  space: string
  onClose: () => void
  onOpened: () => void
}

/** OpenBranchDialog 开分支：分支名原样交给服务器判定，开好后提示实例身份与端口。 */
export function OpenBranchDialog(props: OpenBranchDialogProps): JSX.Element {
  const { space, onClose, onOpened } = props
  const call = useCall()
  const toast = useToast()
  const [branch, setBranch] = React.useState('')

  const submit = React.useCallback(async () => {
    const opened = await call('branches.open', { space, branch })
    const ports = formatPorts(opened.ports)
    toast.success(`已开分支 ${opened.branch}（实例身份 ${opened.instance}${ports ? `，端口 ${ports}` : ''}）`)
    onOpened()
    onClose()
  }, [branch, call, onClose, onOpened, space, toast])

  return (
    <Dialog
      title="开分支"
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <AsyncButton variant="primary" onRun={submit} disabled={!branch}>
            开分支
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <TextField
          id="cc-open-branch-name"
          label="分支名"
          placeholder="012-sync-engine/storage"
          help="格式为 <三位编号-任务名>/<主题>，主题用英文小写与连字符；会按仓库的适配器分配端口并改写文件"
          value={branch}
          onChange={event => setBranch(event.target.value)}
        />
      </div>
    </Dialog>
  )
}
