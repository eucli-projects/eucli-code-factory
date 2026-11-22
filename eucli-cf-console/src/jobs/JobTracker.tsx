import * as React from 'react'
import type { Job } from '../api/types.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import { BackendError } from '../backend/errors.ts'
import { formatDuration, jobStateLabel, jobStateTone } from '../format.ts'
import { POLL } from '../hooks/usePolling.ts'
import { useWindowActive } from '../shell/useWindowActive.ts'
import { Badge } from '../ui/Badge.tsx'
import { useToast } from '../ui/Toast.tsx'
import type { Tracked } from './jobState.ts'
import { isDone, prune, update, upsert } from './jobState.ts'

const KEEP_DONE_MS = 60_000

type JobTrackerValue = {
  track: (job: Job, label: string) => void
  tracked: Tracked[]
  version: number
}

const JobTrackerContext = React.createContext<JobTrackerValue | null>(null)

/** JobTrackerProvider 逐个查询被跟踪的作业，并在结束时提示。 */
export function JobTrackerProvider(props: { children: React.ReactNode }): JSX.Element {
  const call = useCall()
  const toast = useToast()
  const active = useWindowActive()
  const [tracked, setTracked] = React.useState<Tracked[]>([])
  const [version, setVersion] = React.useState(0)
  const [now, setNow] = React.useState(() => Date.now())

  const trackedRef = React.useRef(tracked)
  trackedRef.current = tracked
  const callRef = React.useRef(call)
  callRef.current = call
  const toastRef = React.useRef(toast)
  toastRef.current = toast

  const track = React.useCallback((job: Job, label: string) => {
    setTracked(current => upsert(current, job, label, Date.now()))
  }, [])

  // 未结束的作业逐个查询（不并发：上一轮没跑完就跳过这一拍），窗口不活跃时暂停。
  const pollingRef = React.useRef(false)
  React.useEffect(() => {
    if (!active) return
    let cancelled = false
    const timer = setInterval(() => {
      if (pollingRef.current) return
      pollingRef.current = true
      void (async () => {
        try {
          const pending = trackedRef.current.filter(item => !isDone(item.job))
          for (const item of pending) {
            if (cancelled) return
            const id = item.job.id
            try {
              const job = await callRef.current('jobs.get', { job: id })
              if (cancelled) return
              setTracked(current => update(current, job))
              if (isDone(job)) {
                if (job.state === 'succeeded') {
                  toastRef.current.success(`${item.label}完成`)
                } else {
                  toastRef.current.error(new BackendError('server-error', job.reason ?? '未知原因'), `${item.label}失败`)
                }
                setVersion(current => current + 1)
              }
            } catch (error) {
              if (cancelled) return
              toastRef.current.error(error, `查询作业 ${id} 失败`)
              setTracked(current => current.filter(entry => entry.job.id !== id))
            }
          }
        } finally {
          pollingRef.current = false
        }
      })()
    }, POLL.trackedJob)
    return () => {
      cancelled = true
      clearInterval(timer)
    }
  }, [active])

  // 已结束的项保留 60 秒后清理；同时驱动已用时间显示。
  React.useEffect(() => {
    if (!active) return
    const timer = setInterval(() => {
      const stamp = Date.now()
      setNow(stamp)
      setTracked(current => {
        const next = prune(current, stamp, KEEP_DONE_MS)
        return next.length === current.length ? current : next
      })
    }, POLL.trackedJob)
    return () => clearInterval(timer)
  }, [active])

  const value = React.useMemo<JobTrackerValue>(() => ({ track, tracked, version }), [track, tracked, version])

  return (
    <JobTrackerContext.Provider value={value}>
      {props.children}
      <JobTrackerOverlay tracked={tracked} now={now} />
    </JobTrackerContext.Provider>
  )
}

/** useJobTracker 让页面跟踪作业并读到被跟踪列表。 */
export function useJobTracker(): JobTrackerValue {
  const value = React.useContext(JobTrackerContext)
  if (!value) throw new Error('useJobTracker 必须在 JobTrackerProvider 内使用')
  return value
}

function JobTrackerOverlay(props: { tracked: Tracked[]; now: number }): JSX.Element | null {
  const { tracked, now } = props
  if (tracked.length === 0) return null
  return (
    <div className="cc-jobtracker" aria-label="进行中的操作">
      <strong className="cc-jobtracker__title">进行中的操作</strong>
      <ul className="cc-jobtracker__list">
        {tracked.map(item => {
          const done = isDone(item.job)
          const end = item.job.finished ? Date.parse(item.job.finished) : Number.NaN
          const elapsed = (Number.isNaN(end) ? now : end) - item.addedAt
          return (
            <li key={item.job.id} className="cc-jobtracker__item">
              <span className="cc-jobtracker__label" title={item.job.id}>
                {item.label}
              </span>
              <Badge tone={jobStateTone(item.job.state)}>{jobStateLabel(item.job.state)}</Badge>
              <span className="cc-jobtracker__elapsed">{formatDuration(Math.max(0, elapsed))}</span>
              {done && item.job.reason ? (
                <span className="cc-jobtracker__reason" title={item.job.reason}>
                  {item.job.reason}
                </span>
              ) : null}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
