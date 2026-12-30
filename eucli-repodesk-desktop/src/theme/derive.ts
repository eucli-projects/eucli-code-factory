import {
  adjustLightness,
  ensureContrast,
  formatShadow,
  mixColors,
  parseCssColor,
  pickReadableOn,
  withAlpha,
} from './colorMath.ts'
import { BASE_COLOR_KEYS, type BaseColors, type ColorThemeMode, type ColorThemePreset } from './presets.ts'

export type ThemeTokens = {
  canvas: string
  surface: string
  surfaceMuted: string
  surfaceStrong: string
  topbar: string
  toolbar: string
  codeBg: string
  codeText: string
  text: string
  textMuted: string
  textOnAccent: string
  border: string
  borderStrong: string
  accent: string
  accentHover: string
  accentSoft: string
  accentRing: string
  secondary: string
  secondarySoft: string
  hoverBg: string
  tabHoverBg: string
  inputBg: string
  inputFocusBg: string
  inputFocusBorder: string
  controlText: string
  disabledText: string
  closeHoverBg: string
  closeHoverText: string
  success: string
  successSoft: string
  warning: string
  warningSoft: string
  danger: string
  dangerSoft: string
  scrollbarThumb: string
  sliderTrack: string
  sliderThumbBorder: string
  sliderThumbInner: string
  cardShadow: string
  shadowSoft: string
  shadowStrong: string
  overlayBackdrop: string
  toastBg: string
  toastText: string
  toastBorder: string
  toastShadow: string
  toastWarningBorder: string
  toastErrorBg: string
  toastErrorText: string
  toastErrorBorder: string
  toastInfoIcon: string
  toastSuccessIcon: string
  toastWarningIcon: string
  toastErrorIcon: string
  toastActionBg: string
  toastActionHoverBg: string
  toastActionText: string
  toastCloseBg: string
  toastCloseHoverBg: string
  toastCloseText: string
  toastRingTrack: string
  toastFocusRing: string
}

const CACHE_LIMIT = 32
const derivedCache = new Map<string, ThemeTokens>()

export function colorThemeSignature(preset: Pick<ColorThemePreset, 'mode' | 'baseColors'>): string {
  const parts: string[] = [preset.mode]
  for (const key of BASE_COLOR_KEYS) {
    parts.push(preset.baseColors[key])
  }
  return parts.join('\u0000')
}

type ModeProfile = {
  surfaceMutedMix: number
  surfaceStrongMix: number
  toolbarAlpha: number
  textMutedAlpha: number
  accentHoverTarget: string
  accentSoftAlpha: number
  accentRingAlpha: number
  secondarySoftAlpha: number
  hoverBgAlpha: number
  tabHoverBgAlpha: number
  successSoftAlpha: number
  warningSoftAlpha: number
  dangerSoftAlpha: number
  sliderTrackAlpha: number
  cardShadowAlpha: number
  shadowSoftAlpha: number
  shadowStrongAlpha: number
  overlayBackdropAlpha: number
  toastShadowAlpha: number
}

const MODE_PROFILES: Record<ColorThemeMode, ModeProfile> = {
  dark: {
    surfaceMutedMix: 0.08,
    surfaceStrongMix: 0.14,
    toolbarAlpha: 0.09,
    textMutedAlpha: 0.68,
    accentHoverTarget: '#ffffff',
    accentSoftAlpha: 0.22,
    accentRingAlpha: 0.42,
    secondarySoftAlpha: 0.2,
    hoverBgAlpha: 0.08,
    tabHoverBgAlpha: 0.1,
    successSoftAlpha: 0.2,
    warningSoftAlpha: 0.2,
    dangerSoftAlpha: 0.2,
    sliderTrackAlpha: 0.22,
    cardShadowAlpha: 0.24,
    shadowSoftAlpha: 0.32,
    shadowStrongAlpha: 0.48,
    overlayBackdropAlpha: 0.64,
    toastShadowAlpha: 0.46,
  },
  light: {
    surfaceMutedMix: 0.045,
    surfaceStrongMix: 0.08,
    toolbarAlpha: 0.05,
    textMutedAlpha: 0.62,
    accentHoverTarget: '#000000',
    accentSoftAlpha: 0.13,
    accentRingAlpha: 0.32,
    secondarySoftAlpha: 0.12,
    hoverBgAlpha: 0.05,
    tabHoverBgAlpha: 0.065,
    successSoftAlpha: 0.13,
    warningSoftAlpha: 0.14,
    dangerSoftAlpha: 0.12,
    sliderTrackAlpha: 0.14,
    cardShadowAlpha: 0.055,
    shadowSoftAlpha: 0.1,
    shadowStrongAlpha: 0.2,
    overlayBackdropAlpha: 0.42,
    toastShadowAlpha: 0.24,
  },
}

function deriveBorderStrong(base: BaseColors): string {
  const parsedBorder = parseCssColor(base.border)
  const borderAlpha = parsedBorder?.a ?? 0
  return withAlpha(
    parsedBorder ? base.border : base.text,
    borderAlpha <= 0.001 ? 0 : Math.min(1, borderAlpha * 1.45),
  )
}

function deriveToastTokens(base: BaseColors, mode: ColorThemeMode, profile: ModeProfile) {
  const isDark = mode === 'dark'
  const toastBg = isDark
    ? withAlpha(mixColors(base.surface, base.text, 0.16), 0.96)
    : withAlpha(mixColors(base.text, '#000000', 0.15), 0.94)
  const toastText = pickReadableOn(toastBg)
  const toastErrorBg = withAlpha(adjustLightness(base.danger, isDark ? -0.22 : -0.14), 0.96)
  const toastErrorText = pickReadableOn(toastErrorBg)
  const toastSuccessIcon = ensureContrast(isDark ? base.success : adjustLightness(base.success, 0.24), toastBg, 'dark', 3)
  const toastInfoIcon = ensureContrast(isDark ? base.primary : adjustLightness(base.primary, 0.28), toastBg, 'dark', 3)
  const toastWarningIcon = ensureContrast(isDark ? base.warning : adjustLightness(base.warning, 0.22), toastBg, 'dark', 3)
  const toastErrorIcon = ensureContrast(adjustLightness(base.danger, 0.34), toastErrorBg, 'dark', 3)

  return {
    toastBg,
    toastText,
    toastBorder: withAlpha(toastText, 0.16),
    toastShadow: formatShadow(base.text, profile.toastShadowAlpha, 28, 0, 0, 10),
    toastWarningBorder: withAlpha(base.warning, 0.42),
    toastErrorBg,
    toastErrorText,
    toastErrorBorder: withAlpha(toastErrorText, 0.28),
    toastInfoIcon,
    toastSuccessIcon,
    toastWarningIcon,
    toastErrorIcon,
    toastActionBg: withAlpha(toastText, 0.14),
    toastActionHoverBg: withAlpha(toastText, 0.24),
    toastActionText: toastSuccessIcon,
    toastCloseBg: withAlpha(toastText, 0.12),
    toastCloseHoverBg: withAlpha(toastText, 0.24),
    toastCloseText: withAlpha(toastText, 0.86),
    toastRingTrack: withAlpha(toastText, 0.24),
    toastFocusRing: withAlpha(toastText, 0.55),
  }
}

export function deriveThemeTokens(base: BaseColors, mode: ColorThemeMode): ThemeTokens {
  const profile = MODE_PROFILES[mode]
  const text = ensureContrast(base.text, base.background, mode, 4.5)
  const textOnAccent = pickReadableOn(base.primary)
  const surfaceMuted = mixColors(base.surface, base.text, profile.surfaceMutedMix)
  const surfaceStrong = mixColors(base.surface, base.text, profile.surfaceStrongMix)
  const overlayBase = mode === 'dark' ? '#000000' : base.text

  return {
    canvas: base.background,
    surface: base.surface,
    surfaceMuted,
    surfaceStrong,
    topbar: base.surface,
    toolbar: withAlpha(base.text, profile.toolbarAlpha),
    codeBg: base.surfaceCode,
    codeText: pickReadableOn(base.surfaceCode),
    text,
    textMuted: withAlpha(text, profile.textMutedAlpha),
    textOnAccent,
    border: base.border,
    borderStrong: deriveBorderStrong(base),
    accent: base.primary,
    accentHover: mixColors(base.primary, profile.accentHoverTarget, 0.16),
    accentSoft: withAlpha(base.primary, profile.accentSoftAlpha),
    accentRing: withAlpha(base.primary, profile.accentRingAlpha),
    secondary: base.secondary,
    secondarySoft: withAlpha(base.secondary, profile.secondarySoftAlpha),
    hoverBg: withAlpha(base.text, profile.hoverBgAlpha),
    tabHoverBg: withAlpha(base.text, profile.tabHoverBgAlpha),
    inputBg: surfaceMuted,
    inputFocusBg: base.surface,
    inputFocusBorder: withAlpha(base.primary, 0.45),
    controlText: withAlpha(text, 0.78),
    disabledText: withAlpha(text, 0.4),
    closeHoverBg: base.danger,
    closeHoverText: pickReadableOn(base.danger),
    success: ensureContrast(base.success, base.surface, mode, 3),
    successSoft: withAlpha(base.success, profile.successSoftAlpha),
    warning: ensureContrast(base.warning, base.surface, mode, 3),
    warningSoft: withAlpha(base.warning, profile.warningSoftAlpha),
    danger: ensureContrast(base.danger, base.surface, mode, 3),
    dangerSoft: withAlpha(base.danger, profile.dangerSoftAlpha),
    scrollbarThumb: base.primary,
    sliderTrack: withAlpha(base.text, profile.sliderTrackAlpha),
    sliderThumbBorder: base.surface,
    sliderThumbInner: withAlpha(textOnAccent, 0.88),
    cardShadow: formatShadow(base.text, profile.cardShadowAlpha, 16, 0, 0, 4),
    shadowSoft: formatShadow(base.text, profile.shadowSoftAlpha, 20, 0, 0, 8),
    shadowStrong: formatShadow(base.text, profile.shadowStrongAlpha, 34, 0, 0, 14),
    overlayBackdrop: withAlpha(overlayBase, profile.overlayBackdropAlpha),
    ...deriveToastTokens(base, mode, profile),
  }
}

export function getThemeTokens(preset: Pick<ColorThemePreset, 'mode' | 'baseColors'>): ThemeTokens {
  const sig = colorThemeSignature(preset)
  const cached = derivedCache.get(sig)
  if (cached) return cached
  const next = deriveThemeTokens(preset.baseColors, preset.mode)
  if (derivedCache.size >= CACHE_LIMIT) {
    const oldest = derivedCache.keys().next().value
    if (typeof oldest === 'string') derivedCache.delete(oldest)
  }
  derivedCache.set(sig, next)
  return next
}

export function themeCssVariables(tokens: ThemeTokens): Record<string, string> {
  return {
    '--cc-canvas': tokens.canvas,
    '--cc-surface': tokens.surface,
    '--cc-surface-muted': tokens.surfaceMuted,
    '--cc-surface-strong': tokens.surfaceStrong,
    '--cc-topbar-bg': tokens.topbar,
    '--cc-toolbar-bg': tokens.toolbar,
    '--cc-code-bg': tokens.codeBg,
    '--cc-code-text': tokens.codeText,
    '--cc-text': tokens.text,
    '--cc-text-muted': tokens.textMuted,
    '--cc-text-on-accent': tokens.textOnAccent,
    '--cc-border': tokens.border,
    '--cc-border-strong': tokens.borderStrong,
    '--cc-accent': tokens.accent,
    '--cc-accent-hover': tokens.accentHover,
    '--cc-accent-soft': tokens.accentSoft,
    '--cc-accent-ring': tokens.accentRing,
    '--cc-secondary': tokens.secondary,
    '--cc-secondary-soft': tokens.secondarySoft,
    '--cc-hover-bg': tokens.hoverBg,
    '--cc-tab-hover-bg': tokens.tabHoverBg,
    '--cc-input-bg': tokens.inputBg,
    '--cc-input-focus-bg': tokens.inputFocusBg,
    '--cc-input-focus-border': tokens.inputFocusBorder,
    '--cc-control-text': tokens.controlText,
    '--cc-disabled-text': tokens.disabledText,
    '--cc-close-hover-bg': tokens.closeHoverBg,
    '--cc-close-hover-text': tokens.closeHoverText,
    '--cc-success': tokens.success,
    '--cc-success-soft': tokens.successSoft,
    '--cc-warning': tokens.warning,
    '--cc-warning-soft': tokens.warningSoft,
    '--cc-danger': tokens.danger,
    '--cc-danger-soft': tokens.dangerSoft,
    '--cc-scrollbar-thumb': tokens.scrollbarThumb,
    '--cc-slider-track': tokens.sliderTrack,
    '--cc-slider-thumb-border': tokens.sliderThumbBorder,
    '--cc-slider-thumb-inner': tokens.sliderThumbInner,
    '--cc-card-shadow': tokens.cardShadow,
    '--cc-shadow-soft': tokens.shadowSoft,
    '--cc-shadow-strong': tokens.shadowStrong,
    '--cc-overlay-backdrop': tokens.overlayBackdrop,
    '--cc-toast-bg': tokens.toastBg,
    '--cc-toast-text': tokens.toastText,
    '--cc-toast-border': tokens.toastBorder,
    '--cc-toast-shadow': tokens.toastShadow,
    '--cc-toast-warning-border': tokens.toastWarningBorder,
    '--cc-toast-error-bg': tokens.toastErrorBg,
    '--cc-toast-error-text': tokens.toastErrorText,
    '--cc-toast-error-border': tokens.toastErrorBorder,
    '--cc-toast-info-icon': tokens.toastInfoIcon,
    '--cc-toast-success-icon': tokens.toastSuccessIcon,
    '--cc-toast-warning-icon': tokens.toastWarningIcon,
    '--cc-toast-error-icon': tokens.toastErrorIcon,
    '--cc-toast-action-bg': tokens.toastActionBg,
    '--cc-toast-action-hover-bg': tokens.toastActionHoverBg,
    '--cc-toast-action-text': tokens.toastActionText,
    '--cc-toast-close-bg': tokens.toastCloseBg,
    '--cc-toast-close-hover-bg': tokens.toastCloseHoverBg,
    '--cc-toast-close-text': tokens.toastCloseText,
    '--cc-toast-ring-track': tokens.toastRingTrack,
    '--cc-toast-focus-ring': tokens.toastFocusRing,
  }
}

export function buildRootThemeCss(preset: Pick<ColorThemePreset, 'mode' | 'baseColors'>): string {
  const vars = themeCssVariables(getThemeTokens(preset))
  const lines = Object.entries(vars).map(([key, value]) => `  ${key}: ${value};`)
  return `:root {\n  color-scheme: ${preset.mode};\n${lines.join('\n')}\n}`
}
