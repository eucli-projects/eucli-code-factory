import * as React from 'react'
import type { BranchStatus, Status } from '../../api/types.ts'
import { shortCommit } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { Mono } from '../../ui/Mono.tsx'

export type BranchesTabProps = {
  status: Status | undefined
  onInspectGit: (targetName: string) => void
}

/** BranchesTab 以只读表格列出全部工作树与本地分支，点击可直接进入 Git 视图。 */
export function BranchesTab(props: BranchesTabProps): JSX.Element {
  const { status, onInspectGit } = props
  const branches = status?.branches ?? []

  if (branches.length === 0) {
    return <EmptyState title="没有可显示的分支或工作树" detail="请确认该仓库包含有效提交或工作树。" />
  }

  return (
    <table className="cc-table">
      <thead>
        <tr>
          <th>分支 / 工作树</th>
          <th>形态</th>
          <th>当前提交</th>
          <th>状态</th>
          <th>查看</th>
        </tr>
      </thead>
      <tbody>
        {branches.map(branch => (
          <BranchRow key={`${branch.name}:${branch.worktree ?? ''}`} branch={branch} onInspectGit={onInspectGit} />
        ))}
      </tbody>
    </table>
  )
}

function BranchRow(props: { branch: BranchStatus; onInspectGit: (name: string) => void }): JSX.Element {
  const { branch, onInspectGit } = props
  const viewable = Boolean(branch.head)

  return (
    <tr>
      <td>
        <div className="cc-branch__name">
          <span className="cc-inline">
            <span>{branch.name}</span>
            {branch.main ? <Badge tone="ok">主分支</Badge> : null}
            {branch.detached ? <Badge tone="warn">分离头指针</Badge> : null}
          </span>
        </div>
        {branch.worktree ? (
          <div className="cc-branch__path">
            <Mono>{branch.worktree}</Mono>
          </div>
        ) : null}
      </td>
      <td>
        {branch.checkedOut ? (
          <Badge tone="neutral">已检出工作树</Badge>
        ) : (
          <span className="cc-muted">仅本地分支</span>
        )}
      </td>
      <td>
        <Mono>{shortCommit(branch.head)}</Mono>
      </td>
      <td>
        {branch.problem ? (
          <Badge tone="bad">{branch.problem}</Badge>
        ) : (
          <span className="cc-muted">正常</span>
        )}
      </td>
      <td>
        <Button
          variant="secondary"
          disabled={!viewable}
          onClick={() => onInspectGit(branch.name)}
        >
          查看 Git
        </Button>
      </td>
    </tr>
  )
}
