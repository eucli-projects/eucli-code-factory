import * as React from 'react'
import { useCall } from '../../backend/BackendProvider.tsx'
import { shell } from '../../shell/shell.ts'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type InitSpaceDialogProps = {
  onClose: () => void
  onSubmitted: () => void
}

/** InitSpaceDialog 新建开发空间：填仓库地址与上级目录，等服务器克隆完成。 */
export function InitSpaceDialog(props: InitSpaceDialogProps): JSX.Element {
  const { onClose, onSubmitted } = props
  const call = useCall()
  const toast = useToast()
  const [source, setSource] = React.useState('')
  const [parent, setParent] = React.useState('')

  const pickParent = React.useCallback(async () => {
    const picked = await shell.pickFolder('选择开发空间的上级目录')
    if (picked) setParent(picked)
  }, [])

  const submit = React.useCallback(async () => {
    const created = await call('spaces.init', { source, parent })
    toast.success(`已创建开发空间 ${created.root}`)
    onSubmitted()
    onClose()
  }, [call, onClose, onSubmitted, parent, source, toast])

  return (
    <Dialog
      title="新建开发空间"
      onClose={onClose}
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <AsyncButton variant="primary" onRun={submit} disabled={!source || !parent}>
            创建
          </AsyncButton>
        </>
      }
    >
      <div className="cc-dialog__form">
        <label className="cc-field" htmlFor="cc-init-source">
          <span className="cc-field__label">仓库地址或本地路径</span>
          <input
            id="cc-init-source"
            className="cc-field__input"
            value={source}
            onChange={event => setSource(event.target.value)}
          />
        </label>
        <div className="cc-field">
          <span className="cc-field__label">创建在哪个目录下</span>
          <div className="cc-field__row">
            <input id="cc-init-parent" className="cc-field__input" value={parent} readOnly />
            <AsyncButton onRun={pickParent}>选择目录</AsyncButton>
          </div>
        </div>
        <p className="cc-muted">会在所选目录下创建 &lt;仓库名&gt;-dev-space 文件夹，并把仓库克隆进去。</p>
      </div>
    </Dialog>
  )
}
