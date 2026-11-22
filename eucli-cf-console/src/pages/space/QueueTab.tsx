import * as React from 'react'
import type { QueueStatus, RoundSummary } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { formatDuration, formatTime, shortCommit } from '../../format.ts'
import { useJobTracker } from '../../jobs/JobTracker.tsx'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Badge } from '../../ui/Badge.tsx'
import { useConfirm } from '../../ui/Confirm.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type QueueTabProps = {
  space: string
  queue: QueueStatus | undefined
  onChanged: () => void
}

/** QueueTab 是合并队列：排队中、最近轮次、各分支最近一次退回。 */
export function QueueTab(props: QueueTabProps): JSX.Element {
  const { space, queue, onChanged } = props
  const call = useCall()
  const toast = useToast()
  const confirm = useConfirm()
  const { track } = useJobTracker()

  const items = queue?.items ?? []
  const rounds = queue?.rounds ?? []
  const rejections = queue?.rejections ?? []

  const runRound = React.useCallback(async () => {
    const ok = await confirm({
      title: '立即开一轮',
      message: '服务器会马上把当前排队的分支叠加到 integration 并跑集成测试。',
      confirmLabel: '开一轮',
    })
    if (!ok) return
    const job = await call('queue.run', { space })
    track(job, '合并一轮')
    toast.info('已提交：合并一轮')
    onChanged()
  }, [call, confirm, onChanged, space, toast, track])

  const maxDuration = rounds.reduce((max, round) => Math.max(max, round.durationMs), 0)

  return (
    <>
      <div className="cc-toolbar">
        <span className="cc-toolbar__meta">
          main <Mono>{shortCommit(queue?.main)}</Mono>
        </span>
        <span title={items.length === 0 ? '队列为空' : undefined}>
          <AsyncButton
            variant="secondary"
            disabled={items.length === 0}
            onRun={runRound}
          >
            立即开一轮
          </AsyncButton>
        </span>
      </div>

      <section className="cc-section">
        <h2 className="cc-section__title">排队中</h2>
        {items.length === 0 ? (
          <p className="cc-muted">队列为空</p>
        ) : (
          <table className="cc-table">
            <thead>
              <tr>
                <th>位置</th>
                <th>分支</th>
                <th>提交号</th>
                <th>排队时间</th>
                <th>优先</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item, index) => (
                <tr key={item.branch}>
                  <td>{index + 1}</td>
                  <td>{item.branch}</td>
                  <td>
                    <Mono>{shortCommit(item.commit)}</Mono>
                  </td>
                  <td>{formatTime(item.time)}</td>
                  <td>{item.priority ? <Badge tone="warn">优先</Badge> : null}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>

      <section className="cc-section">
        <h2 className="cc-section__title">最近轮次</h2>
        {rounds.length === 0 ? (
          <p className="cc-muted">还没有执行过合并</p>
        ) : (
          <div className="cc-rounds">
            {[...rounds].reverse().map((round, index) => (
              <RoundCard
                key={round.number}
                round={round}
                maxDuration={maxDuration}
                defaultOpen={index === 0}
              />
            ))}
          </div>
        )}
      </section>

      {rejections.length > 0 ? (
        <section className="cc-section">
          <h2 className="cc-section__title">各分支最近一次退回</h2>
          <table className="cc-table">
            <thead>
              <tr>
                <th>分支</th>
                <th>轮次</th>
                <th>时间</th>
                <th>类型</th>
                <th>原因</th>
              </tr>
            </thead>
            <tbody>
              {rejections.map(rejection => (
                <RejectionRow key={rejection.branch} rejection={rejection} />
              ))}
            </tbody>
          </table>
        </section>
      ) : null}
    </>
  )
}

type RoundCardProps = {
  round: RoundSummary
  maxDuration: number
  defaultOpen: boolean
}

/** RoundCard 是一轮折叠卡片，卡片头上方有耗时条。 */
function RoundCard(props: RoundCardProps): JSX.Element {
  const { round, maxDuration, defaultOpen } = props
  const [open, setOpen] = React.useState(defaultOpen)
  const ratio = maxDuration > 0 ? Math.max(0, Math.min(1, round.durationMs / maxDuration)) : 0
  const barTone = round.rejected.length > 0 ? 'accent' : 'primary'

  return (
    <article className="cc-round">
      <div className="cc-round__bar">
        <div
          className={`cc-round__bar-fill cc-round__bar-fill--${barTone}`}
          style={{ width: `${(ratio * 100).toFixed(1)}%` }}
        />
      </div>
      <button type="button" className="cc-round__head" onClick={() => setOpen(current => !current)}>
        <span className="cc-round__toggle" aria-hidden="true">
          {open ? '▾' : '▸'}
        </span>
        <strong className="cc-round__title">第 {round.number} 轮</strong>
        <span className="cc-round__meta">{formatTime(round.start)}</span>
        <span className="cc-round__meta">{formatDuration(round.durationMs)}</span>
        <span className="cc-round__meta">
          <Mono>{shortCommit(round.mainBefore)}</Mono> → <Mono>{shortCommit(round.mainAfter)}</Mono>
        </span>
        <span className="cc-round__badges">
          {round.merged.length > 0 ? <Badge tone="ok">进入 main {round.merged.length}</Badge> : null}
          {round.rejected.length > 0 ? <Badge tone="bad">退回 {round.rejected.length}</Badge> : null}
          {round.retireFailures.length > 0 ? (
            <Badge tone="warn">退役失败 {round.retireFailures.length}</Badge>
          ) : null}
        </span>
      </button>

      {open ? (
        <div className="cc-round__body">
          <div className="cc-round__group">
            <h3 className="cc-panel__subtitle">进入 main</h3>
            {round.merged.length === 0 ? (
              <p className="cc-muted">—</p>
            ) : (
              <ul className="cc-plain-list">
                {round.merged.map(branch => (
                  <li key={branch}>{branch}</li>
                ))}
              </ul>
            )}
          </div>
          <div className="cc-round__group">
            <h3 className="cc-panel__subtitle">退回</h3>
            {round.rejected.length === 0 ? (
              <p className="cc-muted">—</p>
            ) : (
              <ul className="cc-reason-list">
                {round.rejected.map(entry => (
                  <li key={entry.branch}>
                    <span className="cc-reason-list__branch">{entry.branch}</span>
                    <Mono>{entry.reason}</Mono>
                  </li>
                ))}
              </ul>
            )}
          </div>
          <div className="cc-round__group">
            <h3 className="cc-panel__subtitle">退役失败</h3>
            {round.retireFailures.length === 0 ? (
              <p className="cc-muted">—</p>
            ) : (
              <ul className="cc-reason-list">
                {round.retireFailures.map(entry => (
                  <li key={entry.branch}>
                    <span className="cc-reason-list__branch">{entry.branch}</span>
                    <Mono>{entry.reason}</Mono>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      ) : null}
    </article>
  )
}

/** RejectionRow 是退回结果的表格行：原因截断一行，点击展开全文。 */
function RejectionRow(props: { rejection: QueueStatus['rejections'][number] }): JSX.Element {
  const { rejection } = props
  const [open, setOpen] = React.useState(false)
  return (
    <tr>
      <td>{rejection.branch}</td>
      <td>{rejection.round}</td>
      <td>{formatTime(rejection.time)}</td>
      <td>{rejection.conflict ? <Badge tone="warn">叠加冲突</Badge> : <Badge tone="bad">测试失败</Badge>}</td>
      <td>
        <button
          type="button"
          className={`cc-reason${open ? ' cc-reason--open' : ''}`}
          title={rejection.reason}
          onClick={() => setOpen(current => !current)}
        >
          {rejection.reason}
        </button>
      </td>
    </tr>
  )
}
