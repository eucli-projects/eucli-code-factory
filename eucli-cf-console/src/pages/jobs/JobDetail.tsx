import * as React from 'react'
import type { Job } from '../../api/types.ts'
import { useCall } from '../../backend/BackendProvider.tsx'
import { formatDuration, formatTime, jobKindLabel, jobStateLabel, jobStateTone } from '../../format.ts'
import { POLL, usePolling } from '../../hooks/usePolling.ts'
import { isDone } from '../../jobs/jobState.ts'
import { AsyncButton } from '../../ui/AsyncButton.tsx'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { useToast } from '../../ui/Toast.tsx'

export type JobDetailProps = {
  jobId: string
  initial: Job
  onClose: () => void
}

/** JobDetail 是右侧详情抽屉：未结束时轮询到结束为止。 */
export function JobDetail(props: JobDetailProps): JSX.Element {
  const { jobId, initial, onClose } = props
  const [finalJob, setFinalJob] = React.useState<Job | undefined>(isDone(initial) ? initial : undefined)
  const onDone = React.useCallback((job: Job) => setFinalJob(job), [])

  return (
    <div className="cc-job-detail">
      <header className="cc-job-detail__header">
        <strong className="cc-job-detail__title">作业详情</strong>
        <Button variant="ghost" onClick={onClose}>
          关闭
        </Button>
      </header>
      {finalJob ? (
        <JobFacts job={finalJob} />
      ) : (
        <LiveJob jobId={jobId} onDone={onDone} />
      )}
    </div>
  )
}

/** LiveJob 轮询未结束的作业；拿到结束状态后交给父组件。 */
function LiveJob(props: { jobId: string; onDone: (job: Job) => void }): JSX.Element | null {
  const { jobId, onDone } = props
  const call = useCall()
  const job = usePolling(() => call('jobs.get', { job: jobId }), POLL.trackedJob, 'job:' + jobId)
  const reported = React.useRef(false)

  React.useEffect(() => {
    if (!job.data || reported.current) return
    if (!isDone(job.data)) return
    reported.current = true
    onDone(job.data)
  }, [job.data, onDone])

  if (!job.data) return null
  return <JobFacts job={job.data} />
}

/** JobFacts 显示一条作业的全部字段。 */
function JobFacts(props: { job: Job }): JSX.Element {
  const { job } = props
  const toast = useToast()

  const copy = React.useCallback(async () => {
    await navigator.clipboard.writeText(job.id)
    toast.success('已复制')
  }, [job.id, toast])

  return (
    <div className="cc-job-detail__body">
      <dl className="cc-panel__facts">
        <dt>类型</dt>
        <dd>{jobKindLabel(job.kind)}</dd>
        <dt>状态</dt>
        <dd>
          <Badge tone={jobStateTone(job.state)}>{jobStateLabel(job.state)}</Badge>
        </dd>
        <dt>对象</dt>
        <dd>{job.target ? <Mono>{job.target}</Mono> : '—'}</dd>
        <dt>开发空间</dt>
        <dd>{job.space ? <Mono>{job.space}</Mono> : '—'}</dd>
        <dt>作业号</dt>
        <dd>
          <Mono>{job.id}</Mono>
        </dd>
        <dt>创建时间</dt>
        <dd>{formatTime(job.created)}</dd>
        <dt>开始时间</dt>
        <dd>{formatTime(job.started)}</dd>
        <dt>结束时间</dt>
        <dd>{formatTime(job.finished)}</dd>
        <dt>耗时</dt>
        <dd>{durationOf(job)}</dd>
      </dl>

      {job.state === 'failed' && job.reason ? (
        <div className="cc-job-detail__reason">
          <h3 className="cc-panel__subtitle">失败原因</h3>
          <pre className="cc-pre cc-pre--bad">{job.reason}</pre>
        </div>
      ) : null}

      {job.state === 'succeeded' && job.result ? (
        <div className="cc-job-detail__result">
          <h3 className="cc-panel__subtitle">结果</h3>
          <pre className="cc-pre">{JSON.stringify(job.result, null, 2)}</pre>
        </div>
      ) : null}

      <div className="cc-form__actions">
        <AsyncButton onRun={copy}>复制作业号</AsyncButton>
      </div>
    </div>
  )
}

/** durationOf 计算开始到结束（未结束则到现在）的耗时。 */
function durationOf(job: Job): string {
  if (!job.started) return '—'
  const start = Date.parse(job.started)
  if (Number.isNaN(start)) return '—'
  const end = job.finished ? Date.parse(job.finished) : Date.now()
  if (Number.isNaN(end)) return '—'
  return formatDuration(Math.max(0, end - start))
}
