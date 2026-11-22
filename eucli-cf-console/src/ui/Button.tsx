import * as React from 'react'

export type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost'

export type ButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant
  busy?: boolean
}

/** Button 是界面里唯一的按钮实现。 */
export function Button(props: ButtonProps): JSX.Element {
  const { variant = 'secondary', busy = false, className, disabled, type = 'button', children, ...rest } = props
  const classes = ['cc-button', `cc-button--${variant}`]
  if (busy) classes.push('cc-button--busy')
  if (className) classes.push(className)
  return (
    <button {...rest} type={type} className={classes.join(' ')} disabled={disabled || busy}>
      {busy ? <span className="cc-spinner cc-spinner--inline" aria-hidden="true" /> : null}
      {children}
    </button>
  )
}
