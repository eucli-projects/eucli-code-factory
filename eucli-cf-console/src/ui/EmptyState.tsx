import * as React from 'react'

/** EmptyState 是列表为空时的占位：标题 + 可选说明 + 可选操作。 */
export function EmptyState(props: {
  title: string
  detail?: React.ReactNode
  action?: React.ReactNode
}): JSX.Element {
  const { title, detail, action } = props
  return (
    <div className="cc-empty">
      <strong className="cc-empty__title">{title}</strong>
      {detail ? <p className="cc-empty__detail">{detail}</p> : null}
      {action ? <div className="cc-empty__action">{action}</div> : null}
    </div>
  )
}
