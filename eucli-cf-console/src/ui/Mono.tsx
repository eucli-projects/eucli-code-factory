import * as React from 'react'

/** Mono 用等宽字体显示提交号、作业号、路径等，悬停显示全文。 */
export function Mono(props: { children: React.ReactNode; title?: string }): JSX.Element {
  const text = React.Children.toArray(props.children)
    .filter(child => typeof child === 'string' || typeof child === 'number')
    .join('')
  const title = props.title ?? (text || undefined)
  return (
    <span className="cc-mono" title={title}>
      {props.children}
    </span>
  )
}
