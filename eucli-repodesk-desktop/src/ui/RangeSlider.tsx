import * as React from 'react'

type RangeSliderProps = {
  label: string
  value: number
  min: number
  max: number
  step: number
  onChange: (value: number) => void
  onCommit?: (value: number) => void
  formatValue?: (value: number) => string
  disabled?: boolean
  compact?: boolean
}

export function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

export function decimalPlaces(value: number): number {
  const text = String(value)
  const dotIndex = text.indexOf('.')
  return dotIndex === -1 ? 0 : text.length - dotIndex - 1
}

export function snapValue(value: number, min: number, max: number, step: number): number {
  const bounded = clamp(value, min, max)
  if (!Number.isFinite(step) || step <= 0 || max <= min) {
    return bounded
  }
  const next = min + Math.round((bounded - min) / step) * step
  return Number(clamp(next, min, max).toFixed(decimalPlaces(step)))
}

/** 零依赖自绘数值滑动条：带清晰的凹槽底轨、主题色进度填充与可拖动游标，支持指针与键盘微调。 */
export function RangeSlider(props: RangeSliderProps): JSX.Element {
  const {
    label,
    value,
    min,
    max,
    step,
    onChange,
    onCommit,
    formatValue = String,
    disabled = false,
    compact = false,
  } = props
  const sliderRef = React.useRef<HTMLDivElement | null>(null)
  const activePointerIdRef = React.useRef<number | null>(null)
  const lastValueRef = React.useRef<number>(snapValue(value, min, max, step))
  const safeValue = snapValue(value, min, max, step)
  lastValueRef.current = safeValue
  const ratio = max === min ? 0 : (safeValue - min) / (max - min)
  const percent = `${ratio * 100}%`
  const displayValue = formatValue(safeValue)

  const updateFromClientX = React.useCallback(
    (clientX: number) => {
      const slider = sliderRef.current
      if (!slider) return
      const rect = slider.getBoundingClientRect()
      const nextRatio = rect.width <= 0 ? 0 : clamp((clientX - rect.left) / rect.width, 0, 1)
      const nextValue = snapValue(min + nextRatio * (max - min), min, max, step)
      lastValueRef.current = nextValue
      onChange(nextValue)
    },
    [max, min, onChange, step],
  )

  const onPointerDown = React.useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      if (disabled || event.button !== 0) return
      activePointerIdRef.current = event.pointerId
      try {
        event.currentTarget.setPointerCapture(event.pointerId)
      } catch (error) {
        if (!(error instanceof DOMException)) throw error
      }
      updateFromClientX(event.clientX)
    },
    [disabled, updateFromClientX],
  )

  const onPointerMove = React.useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      if (disabled || activePointerIdRef.current !== event.pointerId) return
      updateFromClientX(event.clientX)
    },
    [disabled, updateFromClientX],
  )

  const onPointerEnd = React.useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      if (activePointerIdRef.current !== event.pointerId) return
      activePointerIdRef.current = null
      try {
        if (event.currentTarget.hasPointerCapture(event.pointerId)) {
          event.currentTarget.releasePointerCapture(event.pointerId)
        }
      } catch (error) {
        if (!(error instanceof DOMException)) throw error
      }
      onCommit?.(lastValueRef.current)
    },
    [onCommit],
  )

  const setByDelta = React.useCallback(
    (delta: number) => {
      const next = snapValue(safeValue + delta, min, max, step)
      lastValueRef.current = next
      onChange(next)
      onCommit?.(next)
    },
    [max, min, onChange, onCommit, safeValue, step],
  )

  const onKeyDown = React.useCallback(
    (event: React.KeyboardEvent<HTMLDivElement>) => {
      if (disabled) return
      if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') {
        event.preventDefault()
        setByDelta(-step)
        return
      }
      if (event.key === 'ArrowRight' || event.key === 'ArrowUp') {
        event.preventDefault()
        setByDelta(step)
        return
      }
      if (event.key === 'PageDown') {
        event.preventDefault()
        setByDelta(-step * 10)
        return
      }
      if (event.key === 'PageUp') {
        event.preventDefault()
        setByDelta(step * 10)
        return
      }
      if (event.key === 'Home') {
        event.preventDefault()
        lastValueRef.current = min
        onChange(min)
        onCommit?.(min)
        return
      }
      if (event.key === 'End') {
        event.preventDefault()
        lastValueRef.current = max
        onChange(max)
        onCommit?.(max)
      }
    },
    [disabled, max, min, onChange, onCommit, setByDelta, step],
  )

  return (
    <div className={`cc-slider${compact ? ' is-compact' : ''}`}>
      <div className="cc-slider__header">
        <span className="cc-slider__label">{label}</span>
        <output className="cc-slider__value" aria-live="polite">
          {displayValue}
        </output>
      </div>

      <div
        ref={sliderRef}
        className="cc-slider__field"
        role="slider"
        tabIndex={disabled ? -1 : 0}
        aria-label={label}
        aria-valuemin={min}
        aria-valuemax={max}
        aria-valuenow={safeValue}
        aria-valuetext={displayValue}
        aria-disabled={disabled || undefined}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerEnd}
        onPointerCancel={onPointerEnd}
        onKeyDown={onKeyDown}
      >
        <div className="cc-slider__track" data-slider-track="true" aria-hidden="true">
          <div className="cc-slider__fill" data-slider-fill="true" style={{ width: percent }} />
        </div>
        <div className="cc-slider__thumb" style={{ left: percent }} aria-hidden="true" />
      </div>
    </div>
  )
}
