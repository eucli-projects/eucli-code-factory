import * as React from 'react'

/** Loading 是居中的转圈与文案。 */
export function Loading(props: { text?: string }): JSX.Element {
  return (
    <div className="cc-loading" role="status">
      <span className="cc-spinner" aria-hidden="true" />
      <span className="cc-loading__text">{props.text ?? '加载中'}</span>
    </div>
  )
}
