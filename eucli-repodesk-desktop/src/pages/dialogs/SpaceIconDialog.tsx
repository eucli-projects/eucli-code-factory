import * as React from 'react'
import type { Registration } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { spaceName } from '../../format.ts'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { Dialog } from '../../ui/Dialog.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { useToast } from '../../ui/Toast.tsx'
import { inspectSvgPreview } from '../overview/iconModel.ts'
import { SpaceIcon } from '../overview/SpaceIcon.tsx'

export type SpaceIconDialogProps = {
  space: Registration
  onClose: () => void
  onSaved: () => void
}

/** SpaceIconDialog 编辑并实时预览仓库的自定义 SVG 图标，也可一键清除恢复默认占位图标。 */
export function SpaceIconDialog(props: SpaceIconDialogProps): JSX.Element {
  const { space, onClose, onSaved } = props
  const call = useCall()
  const toast = useToast()
  const [svg, setSvg] = React.useState(space.iconSvg ?? '')

  const preview = inspectSvgPreview(svg)
  const previewSvg = preview.kind === 'valid' ? preview.svg : undefined
  const title = spaceName(space.root)

  const saveIcon = React.useCallback(async () => {
    await call('spaces.setIcon', { space: space.id, iconSvg: svg })
    toast.success(`已保存 ${title} 的自定义图标`)
    onSaved()
    onClose()
  }, [call, onClose, onSaved, space.id, svg, title, toast])

  const clearIcon = React.useCallback(async () => {
    await call('spaces.clearIcon', { space: space.id })
    toast.success(`已恢复 ${title} 的默认图标`)
    onSaved()
    onClose()
  }, [call, onClose, onSaved, space.id, title, toast])

  return (
    <Dialog
      title={`设置图标 · ${title}`}
      onClose={onClose}
      footer={
        <div className="cc-icon-dialog__footer">
          {space.iconSvg ? (
            <AsyncButton variant="danger" onRun={clearIcon}>
              恢复默认图标
            </AsyncButton>
          ) : (
            <span />
          )}
          <div className="cc-icon-dialog__footer-right">
            <Button variant="secondary" onClick={onClose}>
              取消
            </Button>
            <AsyncButton variant="primary" onRun={saveIcon} disabled={preview.kind !== 'valid'}>
              保存图标
            </AsyncButton>
          </div>
        </div>
      }
    >
      <div className="cc-dialog__form">
        <div className="cc-icon-dialog__preview-box">
          <div className="cc-icon-dialog__preview-samples">
            <div className="cc-icon-dialog__sample">
              <SpaceIcon iconSvg={previewSvg} root={space.root} size="card" />
              <span className="cc-muted">卡片尺寸</span>
            </div>
            <div className="cc-icon-dialog__sample">
              <SpaceIcon iconSvg={previewSvg} root={space.root} size="row" />
              <span className="cc-muted">列表尺寸</span>
            </div>
          </div>
          <div className="cc-icon-dialog__status">
            {preview.kind === 'valid' ? (
              <span className="cc-icon-dialog__ok">SVG 预览正常</span>
            ) : preview.kind === 'invalid' ? (
              <span className="cc-icon-dialog__warn" role="alert">
                {preview.reason}
              </span>
            ) : (
              <span className="cc-muted">粘贴完整 &lt;svg&gt; 代码即可实时预览</span>
            )}
          </div>
        </div>

        <div className="cc-field">
          <label className="cc-field__label" htmlFor="cc-space-icon-svg">
            SVG 代码
          </label>
          <textarea
            id="cc-space-icon-svg"
            className="cc-field__input cc-field__textarea cc-icon-dialog__code"
            rows={8}
            spellCheck={false}
            placeholder='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">...</svg>'
            value={svg}
            onChange={event => setSvg(event.target.value)}
          />
          <p className="cc-field__help">
            命令行同步写入：
            <Mono>{`eucli-rd space icon set --space ${space.id} --file icon.svg`}</Mono>
          </p>
        </div>
      </div>
    </Dialog>
  )
}
