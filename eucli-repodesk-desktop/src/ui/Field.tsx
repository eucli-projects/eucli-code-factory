import * as React from 'react'

type FieldShellProps = {
  label: string
  htmlFor: string
  help?: React.ReactNode
  children: React.ReactNode
}

function FieldShell(props: FieldShellProps): JSX.Element {
  return (
    <div className="cc-field">
      <label className="cc-field__label" htmlFor={props.htmlFor}>
        {props.label}
      </label>
      {props.children}
      {props.help ? <span className="cc-field__help">{props.help}</span> : null}
    </div>
  )
}

export type TextFieldProps = Omit<React.InputHTMLAttributes<HTMLInputElement>, 'id'> & {
  id: string
  label: string
  help?: React.ReactNode
}

/** TextField 是标签 + 输入框 + 可选帮助文字。 */
export function TextField(props: TextFieldProps): JSX.Element {
  const { id, label, help, ...rest } = props
  return (
    <FieldShell label={label} htmlFor={id} help={help}>
      <input {...rest} id={id} className="cc-field__input" />
    </FieldShell>
  )
}
