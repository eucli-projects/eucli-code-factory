import * as React from 'react'

export type SegmentedOption = { value: string; label: string }

/** Segmented 是分段选择，用于状态筛选。 */
export function Segmented(props: {
  options: SegmentedOption[]
  value: string
  onChange: (value: string) => void
  ariaLabel?: string
}): JSX.Element {
  const { options, value, onChange, ariaLabel } = props
  return (
    <div className="cc-segmented" role="group" aria-label={ariaLabel}>
      {options.map(option => (
        <button
          key={option.value}
          type="button"
          aria-pressed={option.value === value}
          className={`cc-segmented__item${option.value === value ? ' cc-segmented__item--active' : ''}`}
          onClick={() => onChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  )
}
