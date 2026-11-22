import * as React from 'react'
import { useCall } from '../../backend/BackendProvider.tsx'
import { useJobTracker } from '../../jobs/JobTracker.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { TextField } from '../../ui/Field.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type OpenBranchDialogProps = {
  space: string
  onClose: () => void
  onSubmitted: () => void
}

/** OpenBranchDialog 开分支：分支名原样交给服务器判定。 */
export function OpenBranchDialog(props: OpenBranchDialogProps): JSX.Element {
  const { space, onClose, onSubmitted } = props
  const call = useCall()
  const toast = useToast()
  const { track } = useJobTracker()
  const [branch, setBranch] = React.useState('')

  const submit = React.useCallback(async () => {
    const job = await call('branches.open', { space, branch })
    const label = `开分支 ${branch}`
    track(job, label)
    toast.info(`已提交：${label}`)
    onSubmitted()
    onClose()
  }, [branch, call, onClose, onSubmitted, space, toast, track])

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
          help="格式为 <三位编号-任务名>/<主题>，主题用英文小写与连字符"
          value={branch}
          onChange={event => setBranch(event.target.value)}
        />
      </div>
    </Dialog>
  )
}
