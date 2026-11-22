import * as React from 'react'
import type { BranchStatus, Job, QueueStatus, Status } from '../../api/types.ts'
import { jobKindLabel, shortCommit } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { busyJob, lastRejection, queueEntry } from '../branchRules.ts'
import { BranchActions } from './BranchActions.tsx'
import { OpenBranchDialog } from '../dialogs/OpenBranchDialog.tsx'

export type BranchesTabProps = {
  space: string
  status: Status | undefined
  queue: QueueStatus | undefined
  activeJobs: Job[]
  onChanged: () => void
}

/** BranchesTab 是分支表格；数据由 SpacePage 持有。 */
export function BranchesTab(props: BranchesTabProps): JSX.Element {
  const { space, status, queue, activeJobs, onChanged } = props
  const [openDialog, setOpenDialog] = React.useState(false)

  const branches = status?.branches ?? []

  if (branches.length === 0) {
    return (
      <>
        <EmptyState
          title="还没有分支"
          action={
            <Button variant="primary" onClick={() => setOpenDialog(true)}>
              开分支
            </Button>
          }
        />
        {openDialog ? (
          <OpenBranchDialog space={space} onClose={() => setOpenDialog(false)} onSubmitted={onChanged} />
        ) : null}
      </>
    )
  }

  return (
    <>
      <div className="cc-toolbar">
        <Button variant="primary" onClick={() => setOpenDialog(true)}>
          开分支
        </Button>
      </div>

      <table className="cc-table">
        <thead>
          <tr>
            <th>分支</th>
            <th>槽位</th>
            <th>端口段</th>
            <th>实例后缀</th>
            <th>调试实例</th>
            <th>最近自测</th>
            <th>当前状态</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          {branches.map(branch => (
            <BranchRow
              key={branch.name}
              space={space}
              branch={branch}
              queue={queue}
              activeJobs={activeJobs}
              onChanged={onChanged}
            />
          ))}
        </tbody>
      </table>

      {openDialog ? (
        <OpenBranchDialog space={space} onClose={() => setOpenDialog(false)} onSubmitted={onChanged} />
      ) : null}
    </>
  )
}

type BranchRowProps = {
  space: string
  branch: BranchStatus
  queue: QueueStatus | undefined
  activeJobs: Job[]
  onChanged: () => void
}

function BranchRow(props: BranchRowProps): JSX.Element {
  const { space, branch, queue, activeJobs, onChanged } = props
  const busy = busyJob(activeJobs, branch.name)
  const queued = queue ? queueEntry(queue, branch.name) : undefined
  const rejection = queue ? lastRejection(queue, branch.name) : undefined

  return (
    <tr>
      <td>
        <div className="cc-branch__name">{branch.name}</div>
        <div className="cc-branch__path">
          <Mono>{branch.worktree}</Mono>
        </div>
      </td>
      <td>{branch.slot}</td>
      <td>{branch.portBase}</td>
      <td>
        <Mono>{branch.suffix}</Mono>
      </td>
      <td>{branch.debugRunning ? <Badge tone="ok">运行中</Badge> : <span className="cc-muted">—</span>}</td>
      <td>
        {branch.lastVerify ? (
          <span className="cc-inline">
            <Badge tone={branch.lastVerify.result === 'passed' ? 'ok' : 'bad'}>
              {branch.lastVerify.result === 'passed' ? '通过' : '失败'}
            </Badge>
            <span title={branch.lastVerify.reason ?? undefined}>
              <Mono>{shortCommit(branch.lastVerify.commit)}</Mono>
            </span>
          </span>
        ) : (
          <span className="cc-muted">未自测</span>
        )}
      </td>
      <td>
        {busy ? (
          <Badge tone="run">{jobKindLabel(busy.kind)}中</Badge>
        ) : queued ? (
          <Badge tone="warn">
            排队第 {queued.position} 位{queued.item.priority ? ' · 优先' : ''}
          </Badge>
        ) : rejection ? (
          <span title={rejection.reason}>
            <Badge tone="bad">被退回</Badge>
          </span>
        ) : null}
      </td>
      <td>
        <BranchActions
          space={space}
          branch={branch}
          busy={busy}
          queued={Boolean(queued)}
          onChanged={onChanged}
        />
      </td>
    </tr>
  )
}
