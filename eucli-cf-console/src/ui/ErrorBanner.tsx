import * as React from 'react'
import type { BackendError } from '../backend/errors.ts'
import { explainError } from '../backend/errors.ts'
import { Button } from './Button.tsx'

/** ErrorBanner 显示错误标题与说明，可带重试按钮。 */
export function ErrorBanner(props: { error: BackendError; onRetry?: () => void }): JSX.Element {
  const { error, onRetry } = props
  const info = explainError(error)
  return (
    <div className="cc-error-banner" role="alert">
      <div className="cc-error-banner__body">
        <strong className="cc-error-banner__title">{info.title}</strong>
        <span className="cc-error-banner__detail">{info.detail}</span>
      </div>
      {onRetry ? (
        <Button variant="ghost" onClick={onRetry}>
          重试
        </Button>
      ) : null}
    </div>
  )
}
