export type SelectOptionTone = 'accent' | 'neutral' | 'warn' | 'danger'

export type SelectOptionBadge = {
  text: string
  tone?: SelectOptionTone
}

export type SelectOption = {
  value: string
  label: string
  badges?: readonly SelectOptionBadge[]
  description?: string
  disabled?: boolean
  title?: string
}

export type SelectSection = {
  id?: string
  label?: string
  options: readonly SelectOption[]
}

export type RectLike = {
  top: number
  bottom: number
  left: number
  right: number
  width: number
  height: number
}

export type ViewportSize = {
  width: number
  height: number
}

export type PopoverPlacementOptions = {
  gap?: number
  edgeMargin?: number
  maxHeight?: number
  minFlipSpace?: number
  minWidth?: number
}

export type PopoverPlacement = {
  side: 'bottom' | 'top'
  top?: number
  bottom?: number
  left: number
  width: number
  maxHeight: number
}

const DEFAULT_GAP = 6
const DEFAULT_EDGE_MARGIN = 12
const DEFAULT_MAX_HEIGHT = 300
const DEFAULT_MIN_FLIP_SPACE = 160

/** 把平铺 options 或分组 sections 统一规整为非空分段列表。 */
export function normalizeSelectSections(
  options?: readonly SelectOption[],
  sections?: readonly SelectSection[],
): readonly SelectSection[] {
  if (sections) {
    return sections.filter(section => section.options.length > 0)
  }
  if (!options || options.length === 0) return []
  return [{ id: '__default__', options }]
}

/** 按展示顺序展开全部选项，供键盘上下导航和值匹配复用。 */
export function flattenSelectSections(sections: readonly SelectSection[]): SelectOption[] {
  const flat: SelectOption[] = []
  for (const section of sections) {
    for (const option of section.options) {
      flat.push(option)
    }
  }
  return flat
}

export function findSelectedIndex(options: readonly SelectOption[], value: string): number {
  return options.findIndex(option => option.value === value)
}

/** 打开下拉面板时的初始高亮项：优先定位当前选中项，不可用时回退到首个可用项。 */
export function initialActiveIndex(options: readonly SelectOption[], value: string): number {
  const selected = findSelectedIndex(options, value)
  if (selected >= 0 && !options[selected].disabled) return selected
  return options.findIndex(option => !option.disabled)
}

/** 键盘高亮移动：自动跳过 disabled 项并在首尾安全回环。 */
export function moveActiveIndex(
  options: readonly SelectOption[],
  currentIndex: number,
  direction: 'next' | 'prev' | 'first' | 'last',
): number {
  const total = options.length
  if (total === 0) return -1

  if (direction === 'first') {
    return options.findIndex(option => !option.disabled)
  }
  if (direction === 'last') {
    for (let i = total - 1; i >= 0; i -= 1) {
      if (!options[i].disabled) return i
    }
    return -1
  }

  const step = direction === 'next' ? 1 : -1
  const validCurrent = currentIndex >= 0 && currentIndex < total
  let cursor = validCurrent ? currentIndex : direction === 'next' ? -1 : total

  for (let tried = 0; tried < total; tried += 1) {
    cursor = (cursor + step + total) % total
    if (!options[cursor].disabled) return cursor
  }
  return -1
}

function clamp(value: number, min: number, max: number): number {
  if (value < min) return min
  if (value > max) return max
  return value
}

/** 根据触发器位置与视口尺寸计算浮层展开方向、坐标、宽度与最大高度，确保不越界也不遮挡触发器。 */
export function computePopoverPlacement(
  trigger: RectLike,
  viewport: ViewportSize,
  opts: PopoverPlacementOptions = {},
): PopoverPlacement {
  const gap = opts.gap ?? DEFAULT_GAP
  const margin = opts.edgeMargin ?? DEFAULT_EDGE_MARGIN
  const preferredMax = opts.maxHeight ?? DEFAULT_MAX_HEIGHT
  const minFlipSpace = opts.minFlipSpace ?? DEFAULT_MIN_FLIP_SPACE
  const minWidth = opts.minWidth ?? 0

  const maxAllowedWidth = Math.max(120, viewport.width - margin * 2)
  const width = Math.min(Math.max(trigger.width, minWidth), maxAllowedWidth)
  const maxLeft = Math.max(margin, viewport.width - margin - width)
  const left = clamp(trigger.left, margin, maxLeft)

  const spaceBelow = viewport.height - trigger.bottom - gap - margin
  const spaceAbove = trigger.top - gap - margin
  const preferBelow = spaceBelow >= Math.min(preferredMax, minFlipSpace) || spaceBelow >= spaceAbove

  if (preferBelow) {
    const rawSpace = Math.floor(Math.max(48, spaceBelow))
    return {
      side: 'bottom',
      top: trigger.bottom + gap,
      bottom: undefined,
      left,
      width,
      maxHeight: Math.min(preferredMax, rawSpace),
    }
  }

  const rawSpace = Math.floor(Math.max(48, spaceAbove))
  return {
    side: 'top',
    top: undefined,
    bottom: Math.max(margin, viewport.height - trigger.top + gap),
    left,
    width,
    maxHeight: Math.min(preferredMax, rawSpace),
  }
}
