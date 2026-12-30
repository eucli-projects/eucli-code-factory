type SwitchProps = {
  checked: boolean
  onChange: (checked: boolean) => void
  label: string
  hint?: string
  disabled?: boolean
  className?: string
}

/** 带平滑弹性过渡动画的胶囊开关控件：统一用于忽略目录开关与壁纸启用开关。 */
export function Switch(props: SwitchProps): JSX.Element {
  const { checked, onChange, label, hint, disabled = false, className } = props
  const classes = ['cc-switch', disabled ? 'is-disabled' : '', className ?? ''].filter(Boolean).join(' ')
  return (
    <label className={classes}>
      <input
        type="checkbox"
        role="switch"
        checked={checked}
        disabled={disabled}
        onChange={event => onChange(event.target.checked)}
      />
      <span className="cc-switch__track" aria-hidden="true">
        <span className="cc-switch__thumb" />
      </span>
      <span className="cc-switch__content">
        <span className="cc-switch__label">{label}</span>
        {hint ? <span className="cc-switch__hint">{hint}</span> : null}
      </span>
    </label>
  )
}
