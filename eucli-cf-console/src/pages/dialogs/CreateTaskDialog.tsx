import * as React from 'react'
import { useCall } from '../../backend/BackendProvider.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { TextField } from '../../ui/Field.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type CreateTaskDialogProps = {
  space: string
  onClose: () => void
  onCreated: () => void
}

/** CreateTaskDialog 新建任务：只写任务名，三位编号由服务器顺延。 */
export function CreateTaskDialog(props: CreateTaskDialogProps): JSX.Element {
  const { space, onClose, onCreated } = props
  const call = useCall()
  const toast = useToast()
  const [name, setName] = React.useState('')

  const submit = React.useCallback(async () => {
    const task = await call('tasks.create', { space, name })
    toast.success(`已新建 ${task.name}`)
    onCreated()
    onClose()
  }, [call, name, onClose, onCreated, space, toast])

  return (
    <Dialog
      title="新建任务"
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <AsyncButton variant="primary" onRun={submit} disabled={!name}>
            新建
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <TextField
          id="cc-create-task-name"
          label="任务名"
          placeholder="sync-engine"
          help="只写任务名，三位编号由服务器自动顺延"
          value={name}
          onChange={event => setName(event.target.value)}
        />
      </div>
    </Dialog>
  )
}
