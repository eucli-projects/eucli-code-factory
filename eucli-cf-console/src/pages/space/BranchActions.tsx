import * as React from 'react'
import type { BranchStatus, PullRequest } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { Button } from '../../ui/Button.tsx'
import { useConfirm } from '../../ui/Confirm.tsx'
import { Menu } from '../../ui/Menu.tsx'
import type { MenuItem } from '../../ui/Menu.tsx'
import { useToast } from '../../ui/Toast.tsx'
import { formatPorts } from '../branchRules.ts'
import { CreatePRDialog } from '../dialogs/CreatePRDialog.tsx'

export type BranchActionsProps = {
  space: string
  branch: BranchStatus
  openPR: PullRequest | undefined
  onOpenPrs: () => void
  onChanged: () => void
}

/** BranchActions 是一个分支上的全部操作：提交或查看 PR，以及刷新端口、退役。 */
export function BranchActions(props: BranchActionsProps): JSX.Element {
  const { space, branch, openPR, onOpenPrs, onChanged } = props
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()
  const [createDialog, setCreateDialog] = React.useState(false)
  const name = branch.name

  const refreshPorts = React.useCallback(async () => {
    const result = await call('branches.refreshPorts', { space, branch: name })
    toast.success(
      result.changes.length === 0
        ? `${name} 的端口都可用，未做改动`
        : `已刷新 ${name} 的端口：${formatPorts(result.ports)}`,
    )
    onChanged()
  }, [call, name, onChanged, space, toast])

  const retire = React.useCallback(async () => {
    const ok = await confirm({
      title: '退役分支',
      message: `会删除工作树与本地分支（未提交的改动一并丢弃），并释放端口。${name}`,
      confirmLabel: '退役',
      danger: true,
    })
    if (!ok) return
    await call('branches.retire', { space, branch: name })
    toast.success(`已退役 ${name}`)
    onChanged()
  }, [call, confirm, name, onChanged, space, toast])

  const menu: MenuItem[] = [
    {
      label: '刷新端口',
      onSelect: refreshPorts,
      reason: '端口被别的程序占用时使用；先停掉这个分支自己的应用',
    },
    { label: '退役分支', onSelect: retire, danger: true },
  ]

  return (
    <>
      <div className="cc-actions">
        {openPR ? (
          <Button variant="secondary" onClick={onOpenPrs}>
            查看 PR
          </Button>
        ) : (
          <Button variant="primary" onClick={() => setCreateDialog(true)}>
            提交 PR
          </Button>
        )}
        <Menu items={menu} />
      </div>

      {createDialog ? (
        <CreatePRDialog
          space={space}
          branch={name}
          onClose={() => setCreateDialog(false)}
          onCreated={onChanged}
        />
      ) : null}
    </>
  )
}
