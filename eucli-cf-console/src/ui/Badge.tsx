import * as React from 'react'

export type BadgeTone = 'neutral' | 'ok' | 'warn' | 'bad' | 'run'

/** Badge 显示状态；运行中的徽标带呼吸点。 */
export function Badge(props: { tone: BadgeTone; children: React.ReactNode; title?: string }): JSX.Element {
  const { tone, children, title } = props
  return (
    <span className={`cc-badge cc-badge--${tone}`} title={title}>
      {tone === 'run' ? <span className="cc-badge__dot" aria-hidden="true" /> : null}
      {children}
    </span>
  )
}
