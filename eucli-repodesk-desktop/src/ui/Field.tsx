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

export type SelectOption = { value: string; label: string }

export type SelectFieldProps = Omit<React.SelectHTMLAttributes<HTMLSelectElement>, 'id' | 'children'> & {
  id: string
  label: string
  help?: React.ReactNode
  options: SelectOption[]
}

/** SelectField 是标签 + 下拉选择 + 可选帮助文字。 */
export function SelectField(props: SelectFieldProps): JSX.Element {
  const { id, label, help, options, ...rest } = props
  return (
    <FieldShell label={label} htmlFor={id} help={help}>
      <select {...rest} id={id} className="cc-field__input">
        {options.map(option => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    </FieldShell>
  )
}
