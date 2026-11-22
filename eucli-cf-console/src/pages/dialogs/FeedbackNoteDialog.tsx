import * as React from 'react'
import type { FeedbackStatus } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type FeedbackNoteDialogProps = {
  id: string
  status: FeedbackStatus
  title: string
  onClose: () => void
  onUpdated: () => void
}

/** FeedbackNoteDialog 更新反馈处理状态，可附备注。 */
export function FeedbackNoteDialog(props: FeedbackNoteDialogProps): JSX.Element {
  const { id, status, title, onClose, onUpdated } = props
  const call = useCall()
  const toast = useToast()
  const [note, setNote] = React.useState('')

  const submit = React.useCallback(async () => {
    const trimmed = note.trim()
    await call('feedback.update', trimmed ? { id, status, note: trimmed } : { id, status })
    toast.success('已更新')
    onUpdated()
    onClose()
  }, [call, id, note, onClose, onUpdated, status, toast])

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
            确定
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <label className="cc-field" htmlFor="cc-feedback-note">
          <span className="cc-field__label">备注（可选）</span>
          <textarea
            id="cc-feedback-note"
            className="cc-field__input cc-field__textarea"
            rows={5}
            value={note}
            onChange={event => setNote(event.target.value)}
          />
        </label>
      </div>
    </Dialog>
  )
}
