import * as React from 'react'
import type { Task } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { POLL, usePolling } from '../../hooks/usePolling.ts'
import { useJobTracker } from '../../jobs/JobTracker.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { useConfirm } from '../../ui/Confirm.tsx'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { Loading } from '../../ui/Loading.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { Segmented } from '../../ui/Segmented.tsx'
import { useToast } from '../../ui/Toast.tsx'
import { CreateTaskDialog } from '../dialogs/CreateTaskDialog.tsx'

type TaskStatusFilter = 'active' | 'archived' | 'all'

export type TasksTabProps = {
  space: string
}

/** TasksTab 是管理区任务：状态筛选、新建任务与安全归档。 */
export function TasksTab(props: TasksTabProps): JSX.Element {
  const { space } = props
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()
  const { version } = useJobTracker()
  const [status, setStatus] = React.useState<TaskStatusFilter>('active')
  const [creating, setCreating] = React.useState(false)

  const tasks = usePolling(
    () => call('tasks.list', { space, status }),
    POLL.tasks,
    'tasks:' + space + ':' + status,
  )

  React.useEffect(() => {
    tasks.refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version])

  const archive = React.useCallback(
    async (task: Task) => {
      const ok = await confirm({
        title: '归档任务',
        message: `把任务目录移到管理区 archive，内容不删除。${task.name}`,
        confirmLabel: '归档',
      })
      if (!ok) return
      await call('tasks.archive', { space, task: task.name })
      toast.success(`已归档 ${task.name}`)
      tasks.refresh()
    },
    [call, confirm, space, tasks, toast],
  )

  const list = tasks.data?.tasks ?? []

  return (
    <>
      <div className="cc-toolbar">
        <Segmented
          ariaLabel="任务状态"
          value={status}
          onChange={value => setStatus(value as TaskStatusFilter)}
          options={[
            { value: 'active', label: '进行中' },
            { value: 'archived', label: '已归档' },
            { value: 'all', label: '全部' },
          ]}
        />
        <Button variant="primary" onClick={() => setCreating(true)}>
          新建任务
        </Button>
      </div>

      {tasks.error ? <ErrorBanner error={tasks.error} onRetry={tasks.refresh} /> : null}

      {tasks.loading ? (
        <Loading />
      ) : list.length === 0 ? (
        <EmptyState title="没有符合条件的任务" />
      ) : (
        <table className="cc-table">
          <thead>
            <tr>
              <th>编号</th>
              <th>任务名</th>
              <th>状态</th>
              <th>未收尾分支</th>
              <th>路径</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            {list.map(task => {
              const activeBranches = task.activeBranches ?? []
              const blocked = task.status !== 'active' || activeBranches.length > 0
              return (
                <tr key={task.name}>
                  <td>
                    <Mono>{String(task.number).padStart(3, '0')}</Mono>
                  </td>
                  <td>{task.name}</td>
                  <td>
                    {task.status === 'active' ? (
                      <Badge tone="run">进行中</Badge>
                    ) : (
                      <Badge tone="neutral">已归档</Badge>
                    )}
                  </td>
                  <td>{activeBranches.length > 0 ? activeBranches.join('、') : '—'}</td>
                  <td>
                    <Mono>{task.path}</Mono>
                  </td>
                  <td>
                    {task.status === 'active' ? (
                      <span title={activeBranches.length > 0 ? '还有未收尾的分支' : undefined}>
                        <AsyncButton disabled={blocked} onRun={() => archive(task)}>
                          归档
                        </AsyncButton>
                      </span>
                    ) : null}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}

      {creating ? (
        <CreateTaskDialog
          space={space}
          onClose={() => setCreating(false)}
          onCreated={tasks.refresh}
        />
      ) : null}
    </>
  )
}
