// 零依赖 CSS 颜色运算原语：解析、格式化、混色、明度调节与 WCAG 2.1 对比度计算。

export type CssRgba = { r: number; g: number; b: number; a: number }
export type CssHsla = { h: number; s: number; l: number; a: number }

const HEX_SHORT = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/i
const HEX_LONG = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i
const HEX_ALPHA = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i
const RGB_FN = /^rgba?\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})\s*(?:,\s*(\d*\.?\d+)\s*)?\)$/i

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function hexChannel(token: string, len: number): number {
  const value = Number.parseInt(token, 16)
  return len === 1 ? value * 17 : value
}

function toHexPair(value: number): string {
  return clamp(Math.round(value), 0, 255).toString(16).padStart(2, '0')
}

function formatAlpha(value: number): string {
  return String(Math.round(clamp(value, 0, 1) * 1000) / 1000)
}

export function parseCssColor(value: unknown): CssRgba | null {
  const raw = String(value ?? '').trim()
  if (!raw) return null

  const short = HEX_SHORT.exec(raw)
  if (short) {
    return {
      r: hexChannel(short[1], 1),
      g: hexChannel(short[2], 1),
      b: hexChannel(short[3], 1),
      a: 1,
    }
  }

  const long = HEX_LONG.exec(raw)
  if (long) {
    return {
      r: hexChannel(long[1], 2),
      g: hexChannel(long[2], 2),
      b: hexChannel(long[3], 2),
      a: 1,
    }
  }

  const alpha = HEX_ALPHA.exec(raw)
  if (alpha) {
    return {
      r: hexChannel(alpha[1], 2),
      g: hexChannel(alpha[2], 2),
      b: hexChannel(alpha[3], 2),
      a: clamp(Number.parseInt(alpha[4], 16) / 255, 0, 1),
    }
  }

  const fn = RGB_FN.exec(raw)
  if (fn) {
    const r = Number(fn[1])
    const g = Number(fn[2])
    const b = Number(fn[3])
    if (r > 255 || g > 255 || b > 255) return null
    const a = fn[4] === undefined ? 1 : clamp(Number(fn[4]), 0, 1)
    return { r, g, b, a }
  }

  return null
}

export function formatHexColor(color: CssRgba): string {
  return `#${toHexPair(color.r)}${toHexPair(color.g)}${toHexPair(color.b)}`
}

export function formatCssColor(color: CssRgba): string {
  const r = clamp(Math.round(color.r), 0, 255)
  const g = clamp(Math.round(color.g), 0, 255)
  const b = clamp(Math.round(color.b), 0, 255)
  const a = clamp(color.a, 0, 1)
  if (a >= 0.9995) return formatHexColor({ r, g, b, a: 1 })
  return `rgba(${r}, ${g}, ${b}, ${formatAlpha(a)})`
}

export function assertSafeColorValue(value: unknown, fieldName: string): string {
  const raw = String(value ?? '').trim()
  if (!raw) throw new Error(`${fieldName} 不能为空`)
  if (raw.length > 120) throw new Error(`${fieldName} 过长`)
  if (/[;{}<>]/.test(raw) || /gradient\s*\(|url\s*\(|expression\s*\(|@import|javascript:/i.test(raw)) {
    throw new Error(`${fieldName} 包含不允许的 CSS 表达式`)
  }
  const parsed = parseCssColor(raw)
  if (!parsed) throw new Error(`${fieldName} 不是合法的 hex / rgb / rgba 颜色值`)
  return formatCssColor(parsed)
}

export function rgbToHsl(color: CssRgba): CssHsla {
  const r = clamp(color.r, 0, 255) / 255
  const g = clamp(color.g, 0, 255) / 255
  const b = clamp(color.b, 0, 255) / 255
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const l = (max + min) / 2
  const delta = max - min
  if (delta === 0) return { h: 0, s: 0, l, a: color.a }

  const s = l > 0.5 ? delta / (2 - max - min) : delta / (max + min)
  let h = 0
  if (max === r) h = (g - b) / delta + (g < b ? 6 : 0)
  else if (max === g) h = (b - r) / delta + 2
  else h = (r - g) / delta + 4
  return { h: (h / 6) * 360, s, l, a: color.a }
}

function hueToChannel(p: number, q: number, tInput: number): number {
  let t = tInput
  if (t < 0) t += 1
  if (t > 1) t -= 1
  if (t < 1 / 6) return p + (q - p) * 6 * t
  if (t < 1 / 2) return q
  if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6
  return p
}

export function hslToRgb(hsl: CssHsla): CssRgba {
  const h = (((hsl.h % 360) + 360) % 360) / 360
  const s = clamp(hsl.s, 0, 1)
  const l = clamp(hsl.l, 0, 1)
  if (s === 0) {
    const gray = Math.round(l * 255)
    return { r: gray, g: gray, b: gray, a: clamp(hsl.a, 0, 1) }
  }
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s
  const p = 2 * l - q
  return {
    r: Math.round(hueToChannel(p, q, h + 1 / 3) * 255),
    g: Math.round(hueToChannel(p, q, h) * 255),
    b: Math.round(hueToChannel(p, q, h - 1 / 3) * 255),
    a: clamp(hsl.a, 0, 1),
  }
}

export function mixColors(color1: string, color2: string, ratio: number): string {
  const c1 = parseCssColor(color1)
  const c2 = parseCssColor(color2)
  if (!c1 || !c2) return color1
  const t = clamp(ratio, 0, 1)
  return formatCssColor({
    r: c1.r + (c2.r - c1.r) * t,
    g: c1.g + (c2.g - c1.g) * t,
    b: c1.b + (c2.b - c1.b) * t,
    a: c1.a + (c2.a - c1.a) * t,
  })
}

export function withAlpha(color: string, alpha: number): string {
  const parsed = parseCssColor(color)
  if (!parsed) return color
  return formatCssColor({ ...parsed, a: clamp(alpha, 0, 1) })
}

export function adjustLightness(color: string, delta: number): string {
  const parsed = parseCssColor(color)
  if (!parsed) return color
  const hsl = rgbToHsl(parsed)
  return formatCssColor(hslToRgb({ ...hsl, l: clamp(hsl.l + delta, 0, 1) }))
}

function linearChannel(channel: number): number {
  const srgb = clamp(channel, 0, 255) / 255
  return srgb <= 0.03928 ? srgb / 12.92 : ((srgb + 0.055) / 1.055) ** 2.4
}

export function relativeLuminance(color: CssRgba): number {
  return (
    0.2126 * linearChannel(color.r) +
    0.7152 * linearChannel(color.g) +
    0.0722 * linearChannel(color.b)
  )
}

export function wcagContrast(fg: string, bg: string): number {
  const f = parseCssColor(fg)
  const b = parseCssColor(bg)
  if (!f || !b) return 1
  const l1 = relativeLuminance(f)
  const l2 = relativeLuminance(b)
  const light = Math.max(l1, l2)
  const dark = Math.min(l1, l2)
  return (light + 0.05) / (dark + 0.05)
}

export function pickReadableOn(background: string, light = '#ffffff', dark = '#0f172a'): string {
  return wcagContrast(light, background) >= wcagContrast(dark, background) ? light : dark
}

export function ensureContrast(
  fg: string,
  bg: string,
  mode: 'light' | 'dark',
  minRatio = 4.5,
): string {
  if (wcagContrast(fg, bg) >= minRatio) return fg
  let candidate = fg
  const step = mode === 'dark' ? 0.08 : -0.08
  for (let i = 0; i < 6; i += 1) {
    candidate = adjustLightness(candidate, step)
    if (wcagContrast(candidate, bg) >= minRatio) return candidate
  }
  return pickReadableOn(bg)
}

export function formatShadow(
  color: string,
  opacity: number,
  blur = 16,
  spread = 0,
  offsetX = 0,
  offsetY = 6,
): string {
  const parsed = parseCssColor(color) ?? { r: 15, g: 23, b: 42, a: 1 }
  return `${offsetX}px ${offsetY}px ${blur}px ${spread}px rgba(${Math.round(parsed.r)}, ${Math.round(parsed.g)}, ${Math.round(parsed.b)}, ${formatAlpha(opacity)})`
}
