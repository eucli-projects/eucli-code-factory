import type { BranchStatus, RepoStatus } from '../../api/types.ts'
import { shortCommit } from '../../format.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { branchFilesViewable } from './files/fileTreeModel.ts'

export type BranchesTabProps = {
  branches: BranchStatus[]
  activeRepo?: RepoStatus
  onInspectGit: (targetName: string) => void
  onInspectFiles: (targetName: string) => void
}

/** BranchesTab 以只读表格列出当前仓库的全部工作树与本地分支，点击可直接进入 Git 视图或文件浏览。 */
export function BranchesTab(props: BranchesTabProps): JSX.Element {
  const { branches, activeRepo, onInspectGit, onInspectFiles } = props

  if (branches.length === 0) {
    return <EmptyState title="没有可显示的分支或工作树" detail="请确认该仓库包含有效提交或工作树。" />
  }

  return (
    <>
      {activeRepo ? (
        <div className="cc-toolbar" style={{ marginBottom: 12 }}>
          <strong className="cc-inline">{activeRepo.name}</strong>
          <span className="cc-toolbar__meta">
            <Mono>{activeRepo.root}</Mono>
          </span>
        </div>
      ) : null}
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
            <BranchRow
              key={`${branch.name}:${branch.worktree ?? ''}`}
              branch={branch}
              onInspectGit={onInspectGit}
              onInspectFiles={onInspectFiles}
            />
          ))}
        </tbody>
      </table>
    </>
  )
}

function BranchRow(props: {
  branch: BranchStatus
  onInspectGit: (name: string) => void
  onInspectFiles: (name: string) => void
}): JSX.Element {
  const { branch, onInspectGit, onInspectFiles } = props
  const viewable = Boolean(branch.head)
  const filesCheck = branchFilesViewable(branch)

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
        ) : !branch.head ? (
          <span className="cc-muted">尚无提交</span>
        ) : (
          <span className="cc-muted">正常</span>
        )}
      </td>
      <td>
        <div className="cc-actions">
          <Button
            variant="secondary"
            disabled={!viewable}
            title={!viewable && !branch.problem ? '该分支尚无提交记录' : branch.problem}
            onClick={() => onInspectGit(branch.name)}
          >
            查看 Git
          </Button>
          <Button
            variant="secondary"
            disabled={!filesCheck.viewable}
            title={filesCheck.reason}
            onClick={() => onInspectFiles(branch.name)}
          >
            查看文件
          </Button>
        </div>
      </td>
    </tr>
  )
}
