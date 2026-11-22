import * as React from 'react'
import type { Job, Registration } from '../api/types.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import { formatDuration, formatTime, jobKindLabel, jobStateLabel, jobStateTone, spaceName } from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { useJobTracker } from '../jobs/JobTracker.tsx'
import { Badge } from '../ui/Badge.tsx'
import { EmptyState } from '../ui/EmptyState.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { SelectField } from '../ui/Field.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Mono } from '../ui/Mono.tsx'
import { Segmented } from '../ui/Segmented.tsx'
import { JobDetail } from './jobs/JobDetail.tsx'

type JobStateFilter = 'active' | 'done' | 'all'

/** JobsPage 是作业中心：筛选、列表与右侧详情抽屉。 */
export function JobsPage(): JSX.Element {
  const call = useCall()
  const { version } = useJobTracker()
  const [state, setState] = React.useState<JobStateFilter>('all')
  const [space, setSpace] = React.useState('')
  const [selected, setSelected] = React.useState<Job | undefined>(undefined)

  const spaces = usePolling(() => call('spaces.list', {}), POLL.overview, 'spaces')
  const jobs = usePolling(
    () => call('jobs.list', { space: space || undefined, state, limit: 100 }),
    POLL.jobs,
    'jobs:' + space + ':' + state,
  )

  React.useEffect(() => {
    jobs.refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version])

  const spaceNames = React.useMemo(() => {
    const map = new Map<string, Registration>()
    for (const item of spaces.data ?? []) map.set(item.id, item)
    return map
  }, [spaces.data])

  const spaceOptions = React.useMemo(
    () => [
      { value: '', label: '全部' },
      ...(spaces.data ?? []).map(item => ({ value: item.id, label: spaceName(item.root) })),
    ],
    [spaces.data],
  )

  const list = jobs.data?.items ?? []
  const now = Date.now()

  return (
    <section className="cc-page cc-page--split">
      <div className="cc-page__main">
        <header className="cc-page__header">
          <h1 className="cc-page__title">作业中心</h1>
        </header>

        <div className="cc-toolbar">
          <Segmented
            ariaLabel="作业状态"
            value={state}
            onChange={value => setState(value as JobStateFilter)}
            options={[
              { value: 'active', label: '进行中' },
              { value: 'done', label: '已结束' },
              { value: 'all', label: '全部' },
            ]}
          />
          <div className="cc-toolbar__field">
            <SelectField
              id="cc-jobs-space"
              label="开发空间"
              value={space}
              options={spaceOptions}
              onChange={event => setSpace(event.target.value)}
            />
          </div>
        </div>

        {jobs.error ? <ErrorBanner error={jobs.error} onRetry={jobs.refresh} /> : null}

        {jobs.loading ? (
          <Loading />
        ) : list.length === 0 ? (
          <EmptyState title="没有符合条件的作业" />
        ) : (
          <table className="cc-table cc-table--clickable">
            <thead>
              <tr>
                <th>类型</th>
                <th>对象</th>
                <th>开发空间</th>
                <th>状态</th>
                <th>创建时间</th>
                <th>耗时</th>
                <th>作业号</th>
              </tr>
            </thead>
            <tbody>
              {list.map(job => (
                <tr
                  key={job.id}
                  className={selected?.id === job.id ? 'cc-table__row--selected' : undefined}
                  onClick={() => setSelected(current => (current?.id === job.id ? undefined : job))}
                >
                  <td>{jobKindLabel(job.kind)}</td>
                  <td>{job.target ? <Mono>{job.target}</Mono> : '—'}</td>
                  <td>
                    {job.space ? (
                      spaceNames.has(job.space) ? (
                        spaceName(spaceNames.get(job.space)!.root)
                      ) : (
                        <Mono>{job.space}</Mono>
                      )
                    ) : (
                      '—'
                    )}
                  </td>
                  <td>
                    <Badge tone={jobStateTone(job.state)}>{jobStateLabel(job.state)}</Badge>
                  </td>
                  <td>{formatTime(job.created)}</td>
                  <td>{elapsedLabel(job, now)}</td>
                  <td>
                    <Mono>{job.id}</Mono>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}

        <p className="cc-muted cc-page__footnote">
          服务器保留全部未结束的作业与最近 200 个已结束作业。
        </p>
      </div>

      {selected ? (
        <aside className="cc-drawer">
          <JobDetail key={selected.id} jobId={selected.id} initial={selected} onClose={() => setSelected(undefined)} />
        </aside>
      ) : null}
    </section>
  )
}

/** elapsedLabel 计算从开始到结束（未结束则到现在）的耗时。 */
function elapsedLabel(job: Job, now: number): string {
  if (!job.started) return '—'
  const start = Date.parse(job.started)
  if (Number.isNaN(start)) return '—'
  const end = job.finished ? Date.parse(job.finished) : now
  if (Number.isNaN(end)) return '—'
  return formatDuration(Math.max(0, end - start))
}
