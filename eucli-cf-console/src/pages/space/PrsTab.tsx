import * as React from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import type { PullRequest, PullRequestStatus } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { formatTime, prStatusLabel, prStatusTone, shortCommit } from '../../format.ts'
import { useJobTracker } from '../../jobs/JobTracker.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { useConfirm } from '../../ui/Confirm.tsx'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { Segmented } from '../../ui/Segmented.tsx'
import { useToast } from '../../ui/Toast.tsx'
import { PRNoteDialog } from '../dialogs/PRNoteDialog.tsx'

type PrFilter = PullRequestStatus | 'all'

type NoteDialogState = {
  pr: PullRequest
  status: 'merged' | 'closed'
  title: string
  confirmLabel: string
}

const EMPTY_TITLES: Record<PrFilter, string> = {
  open: '当前没有待处理的 PR',
  merged: '没有已合并的 PR',
  closed: '没有已关闭的 PR',
  all: '还没有 PR',
}

export type PrsTabProps = {
  space: string
  prs: PullRequest[]
  onChanged: () => void
}

/** PrsTab 是 PR 看板：按状态筛选，逐条展示说明与操作。 */
export function PrsTab(props: PrsTabProps): JSX.Element {
  const { space, prs, onChanged } = props
  const [filter, setFilter] = React.useState<PrFilter>('open')
  const [dialog, setDialog] = React.useState<NoteDialogState | undefined>(undefined)

  const counts = React.useMemo<Record<PrFilter, number>>(() => {
    const result: Record<PrFilter, number> = { open: 0, merged: 0, closed: 0, all: prs.length }
    for (const pr of prs) result[pr.status] += 1
    return result
  }, [prs])

  const visible = filter === 'all' ? prs : prs.filter(pr => pr.status === filter)
  const firstOpenId = prs.find(pr => pr.status === 'open')?.id

  const openNoteDialog = React.useCallback((pr: PullRequest, status: 'merged' | 'closed') => {
    setDialog(
      status === 'merged'
        ? { pr, status, title: `标记 ${pr.id} 已合并`, confirmLabel: '标记已合并' }
        : { pr, status, title: `关闭 ${pr.id}`, confirmLabel: '关闭' },
    )
  }, [])

  return (
    <>
      <div className="cc-toolbar">
        <Segmented
          ariaLabel="PR 状态"
          value={filter}
          onChange={value => setFilter(value as PrFilter)}
          options={[
            { value: 'open', label: `待处理 (${counts.open})` },
            { value: 'merged', label: `已合并 (${counts.merged})` },
            { value: 'closed', label: `已关闭 (${counts.closed})` },
            { value: 'all', label: `全部 (${counts.all})` },
          ]}
        />
      </div>

      {visible.length === 0 ? (
        <EmptyState title={EMPTY_TITLES[filter]} />
      ) : (
        <div className="cc-pr-list">
          {visible.map(pr => (
            <PrCard
              key={pr.id}
              space={space}
              pr={pr}
              defaultOpen={pr.id === firstOpenId}
              onChanged={onChanged}
              onNote={openNoteDialog}
            />
          ))}
        </div>
      )}

      {dialog ? (
        <PRNoteDialog
          space={space}
          prId={dialog.pr.id}
          status={dialog.status}
          title={dialog.title}
          confirmLabel={dialog.confirmLabel}
          onClose={() => setDialog(undefined)}
          onUpdated={onChanged}
        />
      ) : null}
    </>
  )
}

type PrCardProps = {
  space: string
  pr: PullRequest
  defaultOpen: boolean
  onChanged: () => void
  onNote: (pr: PullRequest, status: 'merged' | 'closed') => void
}

/** PrCard 是一条 PR：头部与元信息、可折叠的 Markdown 正文与状态操作。 */
function PrCard(props: PrCardProps): JSX.Element {
  const { space, pr, defaultOpen, onChanged, onNote } = props
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()
  const { track } = useJobTracker()
  const [open, setOpen] = React.useState(defaultOpen)

  const stale = pr.branchExists && !pr.headMatchesPR

  const sync = React.useCallback(async () => {
    await call('prs.update', { space, prId: pr.id, sync: true })
    toast.success('已同步最新提交')
    onChanged()
  }, [call, onChanged, pr.id, space, toast])

  const reopen = React.useCallback(async () => {
    await call('prs.update', { space, prId: pr.id, status: 'open' })
    toast.success('已重新打开 PR')
    onChanged()
  }, [call, onChanged, pr.id, space, toast])

  const retire = React.useCallback(async () => {
    const ok = await confirm({
      title: '退役分支',
      message: `会删除分支、工作树与运行区，释放槽位。${pr.branch}`,
      confirmLabel: '退役',
      danger: true,
    })
    if (!ok) return
    const job = await call('branches.retire', { space, branch: pr.branch })
    track(job, `退役 ${pr.branch}`)
    toast.info(`已提交：退役 ${pr.branch}`)
    onChanged()
  }, [call, confirm, onChanged, pr.branch, space, toast, track])

  return (
    <article className="cc-pr-card">
      <header className="cc-pr-card__head">
        <Mono>{pr.id}</Mono>
        <Badge tone={prStatusTone(pr.status)}>{prStatusLabel(pr.status)}</Badge>
        <strong className="cc-pr-card__title">{pr.title}</strong>
        {stale ? <Badge tone="warn">分支有新提交</Badge> : null}
      </header>

      <div className="cc-pr-card__meta">
        <span>分支 {pr.branch}</span>
        <span className="cc-inline">
          提交 <Mono>{shortCommit(pr.commit)}</Mono>
        </span>
        <span>{formatTime(pr.createdAt)}</span>
        {stale ? (
          <span className="cc-inline">
            当前 HEAD <Mono>{shortCommit(pr.currentHead)}</Mono>
          </span>
        ) : null}
        {pr.lastVerify ? (
          <span className="cc-inline">
            最近自测
            <Badge tone={pr.lastVerify.result === 'passed' ? 'ok' : 'bad'}>
              {pr.lastVerify.result === 'passed' ? '通过' : '失败'}
            </Badge>
            <span title={pr.lastVerify.reason ?? undefined}>
              <Mono>{shortCommit(pr.lastVerify.commit)}</Mono>
            </span>
          </span>
        ) : null}
        {pr.branchExists && pr.worktree ? (
          <span className="cc-inline">
            工作树 <Mono>{pr.worktree}</Mono>
          </span>
        ) : null}
      </div>

      {pr.note ? <p className="cc-pr-card__note">操作备注：{pr.note}</p> : null}

      <div className="cc-pr-card__desc">
        <button
          type="button"
          className="cc-pr-card__toggle"
          aria-expanded={open}
          onClick={() => setOpen(current => !current)}
        >
          <span aria-hidden="true">{open ? '▾' : '▸'}</span>
          {open ? '收起描述' : '展开描述'}
        </button>
        {open ? (
          <article className="cc-markdown">
            <Markdown remarkPlugins={[remarkGfm]}>{pr.description}</Markdown>
          </article>
        ) : null}
      </div>

      <div className="cc-pr-card__actions">
        {pr.status === 'open' ? (
          <>
            {stale ? (
              <AsyncButton onRun={sync}>同步最新提交</AsyncButton>
            ) : null}
            <Button variant="primary" onClick={() => onNote(pr, 'merged')}>
              标记已合并
            </Button>
            <Button onClick={() => onNote(pr, 'closed')}>关闭</Button>
          </>
        ) : null}
        {pr.status === 'closed' ? <AsyncButton onRun={reopen}>重新打开</AsyncButton> : null}
        {pr.branchExists ? (
          <AsyncButton variant="danger" onRun={retire}>
            退役分支
          </AsyncButton>
        ) : null}
      </div>
    </article>
  )
}
