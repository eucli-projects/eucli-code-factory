import * as React from 'react'
import { createPortal } from 'react-dom'
import { IconCheck, IconChevronDown } from './Icons.tsx'
import {
  computePopoverPlacement,
  flattenSelectSections,
  initialActiveIndex,
  moveActiveIndex,
  normalizeSelectSections,
  type PopoverPlacement,
  type SelectOption,
  type SelectOptionBadge,
  type SelectSection,
} from './selectModel.ts'

export type { SelectOption, SelectOptionBadge, SelectSection } from './selectModel.ts'

export type SelectProps = {
  value: string
  onChange: (value: string) => void
  options?: readonly SelectOption[]
  sections?: readonly SelectSection[]
  placeholder?: string
  ariaLabel?: string
  leadingIcon?: React.ReactNode
  disabled?: boolean
  className?: string
  minMenuWidth?: number
}

type MenuState =
  | { open: false }
  | { open: true; placement: PopoverPlacement; activeIndex: number }

const CLOSED_STATE: MenuState = { open: false }

/**
 * Select 是遵循无线条空气感视觉体系的自绘下拉选择器：
 * 浮层经 Portal 挂载到 body，避免被侧边栏或卡片容器裁剪，并支持完整键盘导航与多段分组。
 */
export function Select(props: SelectProps): JSX.Element {
  const {
    value,
    onChange,
    options,
    sections,
    placeholder = '请选择',
    ariaLabel,
    leadingIcon,
    disabled = false,
    className,
    minMenuWidth = 180,
  } = props

  const listboxId = React.useId()
  const triggerRef = React.useRef<HTMLButtonElement | null>(null)
  const [menu, setMenu] = React.useState<MenuState>(CLOSED_STATE)

  const normalizedSections = React.useMemo(
    () => normalizeSelectSections(options, sections),
    [options, sections],
  )
  const flatOptions = React.useMemo(
    () => flattenSelectSections(normalizedSections),
    [normalizedSections],
  )
  const selectedOption = React.useMemo(
    () => flatOptions.find(item => item.value === value),
    [flatOptions, value],
  )

  const openMenu = (preferredIndex?: number): void => {
    if (disabled || flatOptions.length === 0) return
    const triggerEl = triggerRef.current
    if (!triggerEl) return
    const rect = triggerEl.getBoundingClientRect()
    const placement = computePopoverPlacement(
      {
        top: rect.top,
        bottom: rect.bottom,
        left: rect.left,
        right: rect.right,
        width: rect.width,
        height: rect.height,
      },
      { width: window.innerWidth, height: window.innerHeight },
      { minWidth: minMenuWidth },
    )
    const activeIndex =
      preferredIndex !== undefined ? preferredIndex : initialActiveIndex(flatOptions, value)
    setMenu({ open: true, placement, activeIndex })
  }

  const closeMenu = (restoreFocus = false): void => {
    setMenu(CLOSED_STATE)
    if (restoreFocus) triggerRef.current?.focus()
  }

  const commitOption = (option: SelectOption | undefined): void => {
    if (!option || option.disabled) return
    closeMenu(true)
    if (option.value !== value) onChange(option.value)
  }

  const handleTriggerClick = (): void => {
    if (menu.open) closeMenu(false)
    else openMenu()
  }

  const handleKeyDown = (event: React.KeyboardEvent<HTMLButtonElement>): void => {
    if (disabled) return
    if (!menu.open) {
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp' || event.key === 'Enter' || event.key === ' ') {
        event.preventDefault()
        openMenu()
      }
      return
    }

    if (event.key === 'Escape') {
      event.preventDefault()
      event.stopPropagation()
      closeMenu(true)
      return
    }
    if (event.key === 'Tab') {
      closeMenu(false)
      return
    }
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault()
      commitOption(flatOptions[menu.activeIndex])
      return
    }

    const dir = keyToDirection(event.key)
    if (!dir) return
    event.preventDefault()
    const nextIndex = moveActiveIndex(flatOptions, menu.activeIndex, dir)
    setMenu(current => (current.open ? { ...current, activeIndex: nextIndex } : current))
  }

  const activeDescendant =
    menu.open && menu.activeIndex >= 0 ? `${listboxId}-opt-${menu.activeIndex}` : undefined

  const triggerClasses = [
    'cc-select__trigger',
    menu.open ? 'cc-select__trigger--open' : '',
    className ?? '',
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <div className="cc-select">
      <button
        ref={triggerRef}
        type="button"
        role="combobox"
        className={triggerClasses}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={menu.open}
        aria-controls={menu.open ? listboxId : undefined}
        aria-activedescendant={activeDescendant}
        data-select-value={value}
        title={selectedOption?.title ?? selectedOption?.label ?? placeholder}
        onClick={handleTriggerClick}
        onKeyDown={handleKeyDown}
      >
        {leadingIcon ? (
          <span className="cc-select__leading" aria-hidden="true">
            {leadingIcon}
          </span>
        ) : null}
        <span className="cc-select__value">
          <span className={selectedOption ? 'cc-select__value-text' : 'cc-select__placeholder'}>
            {selectedOption ? selectedOption.label : placeholder}
          </span>
          {selectedOption?.badges && selectedOption.badges.length > 0 ? (
            <SelectBadges badges={selectedOption.badges} compact />
          ) : null}
        </span>
        <IconChevronDown size={14} className="cc-select__caret" />
      </button>

      {menu.open
        ? createPortal(
            <SelectPopover
              listboxId={listboxId}
              ariaLabel={ariaLabel}
              sections={normalizedSections}
              selectedValue={value}
              activeIndex={menu.activeIndex}
              placement={menu.placement}
              onHoverIndex={index =>
                setMenu(current => (current.open ? { ...current, activeIndex: index } : current))
              }
              onSelect={commitOption}
              onClose={() => closeMenu(false)}
            />,
            document.body,
          )
        : null}
    </div>
  )
}

function keyToDirection(key: string): 'next' | 'prev' | 'first' | 'last' | undefined {
  switch (key) {
    case 'ArrowDown':
      return 'next'
    case 'ArrowUp':
      return 'prev'
    case 'Home':
      return 'first'
    case 'End':
      return 'last'
    default:
      return undefined
  }
}

function SelectBadges(props: { badges: readonly SelectOptionBadge[]; compact?: boolean }): JSX.Element {
  const { badges, compact = false } = props
  return (
    <span className={`cc-select__badges${compact ? ' cc-select__badges--compact' : ''}`}>
      {badges.map(badge => (
        <span
          key={`${badge.text}:${badge.tone ?? 'neutral'}`}
          className={`cc-select__badge cc-select__badge--${badge.tone ?? 'neutral'}`}
        >
          {badge.text}
        </span>
      ))}
    </span>
  )
}

function SelectPopover(props: {
  listboxId: string
  ariaLabel?: string
  sections: readonly SelectSection[]
  selectedValue: string
  activeIndex: number
  placement: PopoverPlacement
  onHoverIndex: (index: number) => void
  onSelect: (option: SelectOption) => void
  onClose: () => void
}): JSX.Element {
  const {
    listboxId,
    ariaLabel,
    sections,
    selectedValue,
    activeIndex,
    placement,
    onHoverIndex,
    onSelect,
    onClose,
  } = props

  let flatCursor = 0

  return (
    <>
      <div
        className="cc-select__backdrop"
        aria-hidden="true"
        onPointerDown={onClose}
        onWheel={onClose}
      />
      <div
        id={listboxId}
        role="listbox"
        aria-label={ariaLabel}
        className={`cc-select__popover cc-select__popover--${placement.side}`}
        style={{
          top: placement.top !== undefined ? `${placement.top}px` : undefined,
          bottom: placement.bottom !== undefined ? `${placement.bottom}px` : undefined,
          left: `${placement.left}px`,
          width: `${placement.width}px`,
          maxHeight: `${placement.maxHeight}px`,
        }}
      >
        {sections.map((section, sectionIdx) => {
          const sectionKey = section.id ?? section.label ?? `section-${sectionIdx}`
          return (
            <div key={sectionKey} className="cc-select__group" role="group" aria-label={section.label}>
              {section.label ? (
                <div className="cc-select__group-label" role="presentation">
                  {section.label}
                </div>
              ) : null}
              {section.options.map(option => {
                const optionIndex = flatCursor
                flatCursor += 1
                const isSelected = option.value === selectedValue
                const isActive = optionIndex === activeIndex
                const classes = [
                  'cc-select__option',
                  isSelected ? 'cc-select__option--selected' : '',
                  isActive ? 'cc-select__option--active' : '',
                  option.disabled ? 'cc-select__option--disabled' : '',
                ]
                  .filter(Boolean)
                  .join(' ')

                return (
                  <button
                    key={option.value}
                    id={`${listboxId}-opt-${optionIndex}`}
                    type="button"
                    role="option"
                    aria-selected={isSelected}
                    aria-disabled={option.disabled || undefined}
                    disabled={option.disabled}
                    data-value={option.value}
                    className={classes}
                    title={option.title ?? option.label}
                    onMouseDown={event => event.preventDefault()}
                    onMouseEnter={() => {
                      if (!option.disabled) onHoverIndex(optionIndex)
                    }}
                    onClick={() => onSelect(option)}
                  >
                    <span className="cc-select__option-main">
                      <span className="cc-select__option-label">{option.label}</span>
                      {option.badges && option.badges.length > 0 ? (
                        <SelectBadges badges={option.badges} />
                      ) : null}
                    </span>
                    <span className="cc-select__option-check" aria-hidden="true">
                      {isSelected ? <IconCheck size={14} /> : null}
                    </span>
                  </button>
                )
              })}
            </div>
          )
        })}
      </div>
    </>
  )
}
