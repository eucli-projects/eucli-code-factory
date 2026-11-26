import * as React from 'react'
import type { BranchStatus, Job, PullRequest } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { jobKindLabel } from '../../format.ts'
import { useJobTracker } from '../../jobs/JobTracker.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Button } from '../../ui/Button.tsx'
import { useConfirm } from '../../ui/Confirm.tsx'
import { Menu } from '../../ui/Menu.tsx'
import type { MenuItem } from '../../ui/Menu.tsx'
import { useToast } from '../../ui/Toast.tsx'
import { canCreatePR } from '../branchRules.ts'
import { CreatePRDialog } from '../dialogs/CreatePRDialog.tsx'

export type BranchActionsProps = {
  space: string
  branch: BranchStatus
  busy: Job | undefined
  openPR: PullRequest | undefined
  onOpenPrs: () => void
  onChanged: () => void
}

/**
 * BranchActions 是一个分支上的全部操作：两个常用按钮 + 其余菜单项。
 * 不可用的菜单项显示为禁用，悬停可见原因。
 */
export function BranchActions(props: BranchActionsProps): JSX.Element {
  const { space, branch, busy, openPR, onOpenPrs, onChanged } = props
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()
  const { track } = useJobTracker()
  const [createDialog, setCreateDialog] = React.useState(false)
  const name = branch.name

  const busyReason = busy ? `该分支正在执行：${jobKindLabel(busy.kind)}` : undefined
  const createPRReason = busyReason ?? '当前提交还没有通过自测'
  const createPRAllowed = canCreatePR(branch, busy, openPR)

  const submitJob = React.useCallback(
    async (run: () => Promise<Job>, label: string) => {
      const job = await run()
      track(job, label)
      toast.info(`已提交：${label}`)
      onChanged()
    },
    [onChanged, toast, track],
  )

  const verify = React.useCallback(async () => {
    await submitJob(() => call('branches.verify', { space, branch: name }), `自测 ${name}`)
  }, [call, name, space, submitJob])

  const seed = React.useCallback(async () => {
    await submitJob(() => call('branches.seed', { space, branch: name }), `生成基线数据 ${name}`)
  }, [call, name, space, submitJob])

  const instanceStart = React.useCallback(async () => {
    await submitJob(
      () => call('branches.instanceStart', { space, branch: name, seed: false }),
      `启动调试实例 ${name}`,
    )
  }, [call, name, space, submitJob])

  const instanceReset = React.useCallback(async () => {
    await submitJob(
      () => call('branches.instanceStart', { space, branch: name, seed: true }),
      `重置数据并启动调试实例 ${name}`,
    )
  }, [call, name, space, submitJob])

  const instanceStop = React.useCallback(async () => {
    await submitJob(
      () => call('branches.instanceStop', { space, branch: name }),
      `停止调试实例 ${name}`,
    )
  }, [call, name, space, submitJob])

  const retire = React.useCallback(async () => {
    const ok = await confirm({
      title: '退役分支',
      message: `会删除分支、工作树与运行区，释放槽位。${name}`,
      confirmLabel: '退役',
      danger: true,
    })
    if (!ok) return
    await submitJob(() => call('branches.retire', { space, branch: name }), `退役 ${name}`)
  }, [call, confirm, name, space, submitJob])

  const menu: MenuItem[] = [
    entry({ label: '生成基线数据', run: seed, blocked: busyReason }),
    entry({
      label: '启动调试实例',
      run: instanceStart,
      blocked: busyReason ?? (branch.debugRunning ? '调试实例已在运行' : undefined),
    }),
    entry({ label: '重置数据并启动调试实例', run: instanceReset, blocked: busyReason }),
    entry({
      label: '停止调试实例',
      run: instanceStop,
      blocked: busyReason ?? (branch.debugRunning ? undefined : '调试实例未运行'),
    }),
    entry({
      label: '退役分支',
      run: retire,
      blocked: busyReason,
      danger: true,
    }),
  ]

  return (
    <>
      <div className="cc-actions">
        <span
          title={busyReason ?? '自测要求工作树已提交干净；会清空数据、正式构建并跑全套回归测试。'}
        >
          <AsyncButton disabled={Boolean(busyReason)} onRun={verify}>
            自测
          </AsyncButton>
        </span>
        {openPR ? (
          <Button variant="secondary" onClick={onOpenPrs}>
            查看 PR
          </Button>
        ) : (
          <span title={createPRAllowed ? undefined : createPRReason}>
            <Button
              variant="primary"
              disabled={!createPRAllowed}
              onClick={() => setCreateDialog(true)}
            >
              提交 PR
            </Button>
          </span>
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

/** entry 生成一个菜单项；blocked 为不可用原因，有值时禁用并作为悬停说明。 */
function entry(options: {
  label: string
  run: () => Promise<void>
  blocked?: string
  danger?: boolean
}): MenuItem {
  const { label, run, blocked, danger } = options
  return { label, onSelect: run, danger, disabled: Boolean(blocked), reason: blocked }
}
