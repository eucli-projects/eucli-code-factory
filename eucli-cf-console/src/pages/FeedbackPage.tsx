import * as React from 'react'
import type { FeedbackEntry, FeedbackKind, FeedbackStatus } from '../api/types.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import {
  feedbackKindLabel,
  feedbackStatusLabel,
  formatTime,
} from '../format.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { useJobTracker } from '../jobs/JobTracker.tsx'
import { Badge } from '../ui/Badge.tsx'
import type { BadgeTone } from '../ui/Badge.tsx'
import { Button } from '../ui/Button.tsx'
import { EmptyState } from '../ui/EmptyState.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { SelectField } from '../ui/Field.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Mono } from '../ui/Mono.tsx'
import { Segmented } from '../ui/Segmented.tsx'
import { FeedbackNoteDialog } from './dialogs/FeedbackNoteDialog.tsx'

type StatusFilter = FeedbackStatus | 'all'

const KIND_TONES: Record<FeedbackKind, BadgeTone> = {
  pain: 'warn',
  bug: 'bad',
  idea: 'ok',
  doc: 'neutral',
}

const STATUS_TONES: Record<FeedbackStatus, BadgeTone> = {
  open: 'run',
  resolved: 'ok',
  dismissed: 'neutral',
}

type DialogState = { entry: FeedbackEntry; status: FeedbackStatus; title: string }

/** FeedbackPage 是体系反馈列表：筛选、标记已解决、驳回与重新打开。 */
export function FeedbackPage(): JSX.Element {
  const call = useCall()
  const { version } = useJobTracker()
  const [status, setStatus] = React.useState<StatusFilter>('open')
  const [kind, setKind] = React.useState('')
  const [dialog, setDialog] = React.useState<DialogState | undefined>(undefined)

  const feedback = usePolling(
    () => call('feedback.list', { status, kind: kind ? (kind as FeedbackKind) : undefined }),
    POLL.feedback,
    'feedback:' + status + ':' + kind,
  )

  React.useEffect(() => {
    feedback.refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [version])

  const list = feedback.data?.items ?? []

  return (
    <section className="cc-page">
      <header className="cc-page__header">
        <h1 className="cc-page__title">体系反馈</h1>
      </header>

      <div className="cc-toolbar">
        <Segmented
          ariaLabel="反馈状态"
          value={status}
          onChange={value => setStatus(value as StatusFilter)}
          options={[
            { value: 'open', label: '待处理' },
            { value: 'resolved', label: '已解决' },
            { value: 'dismissed', label: '已驳回' },
            { value: 'all', label: '全部' },
          ]}
        />
        <div className="cc-toolbar__field">
          <SelectField
            id="cc-feedback-kind"
            label="类型"
            value={kind}
            onChange={event => setKind(event.target.value)}
            options={[
              { value: '', label: '全部' },
              { value: 'pain', label: '卡手' },
              { value: 'bug', label: '缺陷' },
              { value: 'idea', label: '想法' },
              { value: 'doc', label: '文档' },
            ]}
          />
        </div>
      </div>

      {feedback.error ? <ErrorBanner error={feedback.error} onRetry={feedback.refresh} /> : null}

      {feedback.loading ? (
        <Loading />
      ) : list.length === 0 ? (
        <EmptyState title="没有符合条件的反馈" />
      ) : (
        <div className="cc-feedback-list">
          {list.map(entry => (
            <article key={entry.id} className="cc-feedback">
              <header className="cc-feedback__head">
                <Badge tone={KIND_TONES[entry.kind]}>{feedbackKindLabel(entry.kind)}</Badge>
                <strong className="cc-feedback__title">{entry.title}</strong>
                <Badge tone={STATUS_TONES[entry.status]}>{feedbackStatusLabel(entry.status)}</Badge>
                <Mono>{entry.id}</Mono>
                <span className="cc-muted">{formatTime(entry.createdAt)}</span>
              </header>

              <p className="cc-feedback__detail">{entry.detail}</p>

              {entry.spaceRoot || entry.branch || entry.serverVersion ? (
                <div className="cc-feedback__context">
                  {entry.spaceRoot ? <span>开发空间 {entry.spaceRoot}</span> : null}
                  {entry.branch ? <span>分支 {entry.branch}</span> : null}
                  {entry.serverVersion ? <span>服务器版本 {entry.serverVersion}</span> : null}
                </div>
              ) : null}

              {entry.note ? (
                <div className="cc-feedback__note">
                  <span>处理备注：{entry.note}</span>
                  {entry.resolvedAt ? <span className="cc-muted">{formatTime(entry.resolvedAt)}</span> : null}
                </div>
              ) : null}

              <div className="cc-form__actions">
                {entry.status === 'open' ? (
                  <>
                    <Button
                      variant="primary"
                      onClick={() => setDialog({ entry, status: 'resolved', title: '标记已解决' })}
                    >
                      标记已解决
                    </Button>
                    <Button
                      onClick={() => setDialog({ entry, status: 'dismissed', title: '驳回反馈' })}
                    >
                      驳回
                    </Button>
                  </>
                ) : (
                  <Button onClick={() => setDialog({ entry, status: 'open', title: '重新打开' })}>
                    重新打开
                  </Button>
                )}
              </div>
            </article>
          ))}
        </div>
      )}

      {dialog ? (
        <FeedbackNoteDialog
          id={dialog.entry.id}
          status={dialog.status}
          title={dialog.title}
          onClose={() => setDialog(undefined)}
          onUpdated={feedback.refresh}
        />
      ) : null}
    </section>
  )
}
