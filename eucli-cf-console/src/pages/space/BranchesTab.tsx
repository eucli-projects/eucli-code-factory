import * as React from 'react'
import type { BranchStatus, PullRequest, Status } from '../../api/types.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { formatPorts, openPROf } from '../branchRules.ts'
import { BranchActions } from './BranchActions.tsx'
import { OpenBranchDialog } from '../dialogs/OpenBranchDialog.tsx'

export type BranchesTabProps = {
  space: string
  status: Status | undefined
  prs: PullRequest[]
  onOpenPrs: () => void
  onChanged: () => void
}

/** BranchesTab 是分支表格；数据由 SpacePage 持有。 */
export function BranchesTab(props: BranchesTabProps): JSX.Element {
  const { space, status, prs, onOpenPrs, onChanged } = props
  const [openDialog, setOpenDialog] = React.useState(false)

  const branches = status?.branches ?? []
  const dialog = openDialog ? (
    <OpenBranchDialog space={space} onClose={() => setOpenDialog(false)} onOpened={onChanged} />
  ) : null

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
        {dialog}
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
            <th>实例身份</th>
            <th>端口</th>
            <th>PR</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          {branches.map(branch => (
            <BranchRow
              key={branch.name}
              space={space}
              branch={branch}
              prs={prs}
              onOpenPrs={onOpenPrs}
              onChanged={onChanged}
            />
          ))}
        </tbody>
      </table>

      {dialog}
    </>
  )
}

type BranchRowProps = {
  space: string
  branch: BranchStatus
  prs: PullRequest[]
  onOpenPrs: () => void
  onChanged: () => void
}

function BranchRow(props: BranchRowProps): JSX.Element {
  const { space, branch, prs, onOpenPrs, onChanged } = props
  const openPR = openPROf(prs, branch.name)

  return (
    <tr>
      <td>
        <div className="cc-branch__name">{branch.name}</div>
        <div className="cc-branch__path">
          <Mono>{branch.worktree}</Mono>
        </div>
      </td>
      <td>
        <Mono>{branch.instance}</Mono>
      </td>
      <td>
        {branch.ports.length > 0 ? <Mono>{formatPorts(branch.ports)}</Mono> : <span className="cc-muted">—</span>}
      </td>
      <td>
        {openPR ? (
          <span className="cc-inline">
            <Badge tone="warn">{openPR.id}</Badge>
            {openPR.headMatchesPR ? null : <span className="cc-muted">待同步</span>}
          </span>
        ) : (
          <span className="cc-muted">—</span>
        )}
      </td>
      <td>
        <BranchActions space={space} branch={branch} openPR={openPR} onOpenPrs={onOpenPrs} onChanged={onChanged} />
      </td>
    </tr>
  )
}
