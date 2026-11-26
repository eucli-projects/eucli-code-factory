import * as React from 'react'
import { useCall } from '../../backend/BackendProvider.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type PRNoteDialogProps = {
  space: string
  prId: string
  status: 'merged' | 'closed'
  title: string
  confirmLabel: string
  onClose: () => void
  onUpdated: () => void
}

/** PRNoteDialog 流转 PR 状态（标记已合并 / 关闭），可附操作备注。 */
export function PRNoteDialog(props: PRNoteDialogProps): JSX.Element {
  const { space, prId, status, title, confirmLabel, onClose, onUpdated } = props
  const call = useCall()
  const toast = useToast()
  const [note, setNote] = React.useState('')

  const submit = React.useCallback(async () => {
    const trimmed = note.trim()
    await call('prs.update', trimmed ? { space, prId, status, note: trimmed } : { space, prId, status })
    toast.success('已更新 PR 状态')
    onUpdated()
    onClose()
  }, [call, note, onClose, onUpdated, prId, space, status, toast])

  return (
    <Dialog
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <AsyncButton variant="primary" onRun={submit}>
            {confirmLabel}
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <label className="cc-field" htmlFor="cc-pr-note">
          <span className="cc-field__label">备注（可选）</span>
          <textarea
            id="cc-pr-note"
            className="cc-field__input cc-field__textarea"
            rows={4}
            value={note}
            onChange={event => setNote(event.target.value)}
          />
        </label>
      </div>
    </Dialog>
  )
}
