import * as React from 'react'
import type { PullRequest } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { BackendError } from '../../backend/errors.ts'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { TextField } from '../../ui/Field.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type CreatePRDialogProps = {
  space: string
  branch: string
  onClose: () => void
  onCreated: (pr: PullRequest) => void
}

/** CreatePRDialog 把分支提交为一条 PR：标题必填，描述支持 Markdown，提交号取分支当前 HEAD。 */
export function CreatePRDialog(props: CreatePRDialogProps): JSX.Element {
  const { space, branch, onClose, onCreated } = props
  const call = useCall()
  const toast = useToast()
  const [title, setTitle] = React.useState('')
  const [description, setDescription] = React.useState('')
  const [validation, setValidation] = React.useState<string | undefined>(undefined)

  const submit = React.useCallback(async () => {
    const trimmedTitle = title.trim()
    const trimmedDescription = description.trim()
    if (!trimmedTitle || !trimmedDescription) {
      setValidation('标题与描述都不能为空')
      return
    }
    setValidation(undefined)
    const created = await call('prs.create', {
      space,
      branch,
      title: trimmedTitle,
      description: trimmedDescription,
    })
    toast.success(`已提交 PR ${created.id}`)
    onCreated(created)
    onClose()
  }, [branch, call, description, onClose, onCreated, space, title, toast])

  return (
    <Dialog
      title="提交 PR"
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <AsyncButton variant="primary" onRun={submit}>
            提交
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <div className="cc-field">
          <span className="cc-field__label">目标分支</span>
          <Mono>{branch}</Mono>
        </div>

        <TextField
          id="cc-create-pr-title"
          label="标题"
          type="text"
          placeholder="简述本分支的改动"
          value={title}
          onChange={event => {
            setTitle(event.target.value)
            setValidation(undefined)
          }}
        />

        <label className="cc-field" htmlFor="cc-create-pr-description">
          <span className="cc-field__label">描述（支持 Markdown）</span>
          <textarea
            id="cc-create-pr-description"
            className="cc-field__input cc-field__textarea"
            rows={8}
            placeholder="说明改动动机、范围、验证方式与注意事项"
            value={description}
            onChange={event => {
              setDescription(event.target.value)
              setValidation(undefined)
            }}
          />
        </label>

        {validation ? <ErrorBanner error={new BackendError('bad-params', validation)} /> : null}
      </div>
    </Dialog>
  )
}
