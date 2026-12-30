import { BUILTIN_WALLPAPER_ASSETS, isBuiltinWallpaperId } from './presets.ts'

export type WallpaperView = {
  x: number
  y: number
  scale: number
}

export type WallpaperPreset = {
  id: string
  name: string
  kind: 'builtin' | 'file'
  builtinId?: string
  relPath?: string
  view: WallpaperView
}

export type WallpaperSurfaceTuning = {
  veilOpacity: number
  veilBlur: number
  topbarOpacity: number
  topbarBlur: number
}

export type WallpaperSettings = {
  enabled: boolean
  activeId: string
  presets: WallpaperPreset[]
  surface: WallpaperSurfaceTuning
}

export const WALLPAPER_DIR = 'wallpapers'
export const WALLPAPER_MAX_EDGE = 2560
export const WALLPAPER_MIN_SCALE = 1
export const WALLPAPER_MAX_SCALE = 4
export const DEFAULT_WALLPAPER_VIEW: WallpaperView = { x: 50, y: 50, scale: 1 }

export const WALLPAPER_VEIL_OPACITY_MIN = 0
export const WALLPAPER_VEIL_OPACITY_MAX = 96
export const WALLPAPER_VEIL_BLUR_MIN = 0
export const WALLPAPER_VEIL_BLUR_MAX = 24
export const WALLPAPER_TOPBAR_OPACITY_MIN = 0
export const WALLPAPER_TOPBAR_OPACITY_MAX = 100
export const WALLPAPER_TOPBAR_BLUR_MIN = 0
export const WALLPAPER_TOPBAR_BLUR_MAX = 24

export const DEFAULT_WALLPAPER_SURFACE: WallpaperSurfaceTuning = {
  veilOpacity: 78,
  veilBlur: 6,
  topbarOpacity: 82,
  topbarBlur: 10,
}

const WALLPAPER_ID_PATTERN = /^[A-Za-z0-9_-]{1,64}$/
const WALLPAPER_EXTENSIONS = new Set(['png', 'jpg', 'jpeg', 'webp', 'gif'])

function clampNumber(value: unknown, min: number, max: number, fallback: number): number {
  const n = Number(value)
  if (!Number.isFinite(n)) return fallback
  return Math.min(max, Math.max(min, n))
}

export function createWallpaperId(): string {
  return `wp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`
}

export function createWallpaperRelPath(id: string, ext: string): string {
  return `${WALLPAPER_DIR}/${String(id || '').trim()}.${String(ext || 'webp').trim().toLowerCase()}`
}

export function isWallpaperRelPath(raw: unknown): boolean {
  const parts = String(raw || '').trim().split('/')
  if (parts.length !== 2 || parts[0] !== WALLPAPER_DIR) return false
  const dot = parts[1].lastIndexOf('.')
  if (dot <= 0 || dot === parts[1].length - 1) return false
  const id = parts[1].slice(0, dot)
  const ext = parts[1].slice(dot + 1).toLowerCase()
  return WALLPAPER_ID_PATTERN.test(id) && WALLPAPER_EXTENSIONS.has(ext)
}

export function clampWallpaperFocus(value: unknown, fallback = DEFAULT_WALLPAPER_VIEW.x): number {
  return clampNumber(value, 0, 100, fallback)
}

export function clampWallpaperScale(value: unknown, fallback = DEFAULT_WALLPAPER_VIEW.scale): number {
  return clampNumber(value, WALLPAPER_MIN_SCALE, WALLPAPER_MAX_SCALE, fallback)
}

export function normalizeWallpaperView(raw: unknown): WallpaperView {
  const obj = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  return {
    x: clampWallpaperFocus(obj.x, DEFAULT_WALLPAPER_VIEW.x),
    y: clampWallpaperFocus(obj.y, DEFAULT_WALLPAPER_VIEW.y),
    scale: clampWallpaperScale(obj.scale, DEFAULT_WALLPAPER_VIEW.scale),
  }
}

export function wallpaperViewsEqual(a: WallpaperView, b: WallpaperView): boolean {
  return (
    Math.abs(a.x - b.x) < 0.05 &&
    Math.abs(a.y - b.y) < 0.05 &&
    Math.abs(a.scale - b.scale) < 0.005
  )
}

export function applyWallpaperPanDrag(args: {
  startView: WallpaperView
  deltaX: number
  deltaY: number
  viewportWidth: number
  viewportHeight: number
}): WallpaperView {
  const width = Math.max(1, args.viewportWidth)
  const height = Math.max(1, args.viewportHeight)
  const scale = clampWallpaperScale(args.startView.scale)
  return {
    x: clampWallpaperFocus(args.startView.x - (args.deltaX / width) * (100 / scale), args.startView.x),
    y: clampWallpaperFocus(args.startView.y - (args.deltaY / height) * (100 / scale), args.startView.y),
    scale,
  }
}

export function applyWallpaperWheelZoom(view: WallpaperView, deltaY: number): WallpaperView {
  if (!Number.isFinite(deltaY) || deltaY === 0) return view
  const factor = Math.exp(-deltaY / 400)
  return {
    ...view,
    scale: clampWallpaperScale(view.scale * factor, view.scale),
  }
}

export function wallpaperVeilAlpha(opacityPercent: unknown, blurPx: unknown): number {
  const opacity = clampNumber(
    opacityPercent,
    WALLPAPER_VEIL_OPACITY_MIN,
    WALLPAPER_VEIL_OPACITY_MAX,
    DEFAULT_WALLPAPER_SURFACE.veilOpacity,
  )
  const blur = clampNumber(
    blurPx,
    WALLPAPER_VEIL_BLUR_MIN,
    WALLPAPER_VEIL_BLUR_MAX,
    DEFAULT_WALLPAPER_SURFACE.veilBlur,
  )
  return Math.max(opacity / 100, blur > 0 ? 0.01 : 0)
}

export function normalizeWallpaperSurface(raw: unknown): WallpaperSurfaceTuning {
  const obj = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  return {
    veilOpacity: Math.round(
      clampNumber(
        obj.veilOpacity,
        WALLPAPER_VEIL_OPACITY_MIN,
        WALLPAPER_VEIL_OPACITY_MAX,
        DEFAULT_WALLPAPER_SURFACE.veilOpacity,
      ),
    ),
    veilBlur: Math.round(
      clampNumber(
        obj.veilBlur,
        WALLPAPER_VEIL_BLUR_MIN,
        WALLPAPER_VEIL_BLUR_MAX,
        DEFAULT_WALLPAPER_SURFACE.veilBlur,
      ),
    ),
    topbarOpacity: Math.round(
      clampNumber(
        obj.topbarOpacity,
        WALLPAPER_TOPBAR_OPACITY_MIN,
        WALLPAPER_TOPBAR_OPACITY_MAX,
        DEFAULT_WALLPAPER_SURFACE.topbarOpacity,
      ),
    ),
    topbarBlur: Math.round(
      clampNumber(
        obj.topbarBlur,
        WALLPAPER_TOPBAR_BLUR_MIN,
        WALLPAPER_TOPBAR_BLUR_MAX,
        DEFAULT_WALLPAPER_SURFACE.topbarBlur,
      ),
    ),
  }
}

export function defaultBuiltinWallpaperPresets(): WallpaperPreset[] {
  return BUILTIN_WALLPAPER_ASSETS.map(asset => ({
    id: asset.id,
    name: asset.name,
    kind: 'builtin',
    builtinId: asset.id,
    view: { ...DEFAULT_WALLPAPER_VIEW },
  }))
}

export function defaultWallpaperSettings(): WallpaperSettings {
  const presets = defaultBuiltinWallpaperPresets()
  return {
    enabled: false,
    activeId: presets[0]?.id ?? '',
    presets,
    surface: { ...DEFAULT_WALLPAPER_SURFACE },
  }
}

function normalizeBuiltinPreset(
  item: Record<string, unknown>,
  id: string,
  rawBuiltinId: string,
): WallpaperPreset | null {
  const builtinId = isBuiltinWallpaperId(rawBuiltinId) ? rawBuiltinId : id
  if (!isBuiltinWallpaperId(builtinId)) return null
  const asset = BUILTIN_WALLPAPER_ASSETS.find(entry => entry.id === builtinId)
  return {
    id,
    name: String(item.name ?? '').trim().slice(0, 40) || asset?.name || builtinId,
    kind: 'builtin',
    builtinId,
    view: normalizeWallpaperView(item.view),
  }
}

function normalizeFilePreset(item: Record<string, unknown>, id: string): WallpaperPreset | null {
  const relPath = String(item.relPath ?? '').trim()
  if (!isWallpaperRelPath(relPath)) return null
  return {
    id,
    name: String(item.name ?? '').trim().slice(0, 40) || '自定义壁纸',
    kind: 'file',
    relPath,
    view: normalizeWallpaperView(item.view),
  }
}

function normalizeSinglePreset(raw: unknown, seen: Set<string>): WallpaperPreset | null {
  if (!raw || typeof raw !== 'object') return null
  const item = raw as Record<string, unknown>
  const id = String(item.id ?? '').trim()
  if (!WALLPAPER_ID_PATTERN.test(id) || seen.has(id)) return null

  const rawBuiltinId = String(item.builtinId ?? '').trim()
  const isBuiltin = item.kind === 'builtin' || isBuiltinWallpaperId(rawBuiltinId || id)
  const preset = isBuiltin
    ? normalizeBuiltinPreset(item, id, rawBuiltinId)
    : normalizeFilePreset(item, id)
  if (!preset) return null
  seen.add(id)
  return preset
}

export function normalizeWallpaperSettings(raw: unknown): WallpaperSettings {
  const obj = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  const seen = new Set<string>()
  const presets: WallpaperPreset[] = []

  if (Array.isArray(obj.presets)) {
    for (const item of obj.presets) {
      const normalized = normalizeSinglePreset(item, seen)
      if (normalized) presets.push(normalized)
    }
  }

  for (const builtin of defaultBuiltinWallpaperPresets()) {
    if (!seen.has(builtin.id)) {
      seen.add(builtin.id)
      presets.unshift(builtin)
    }
  }

  const activeId = String(obj.activeId ?? '').trim()
  return {
    enabled: obj.enabled === true && presets.length > 0,
    activeId: seen.has(activeId) ? activeId : (presets[0]?.id ?? ''),
    presets,
    surface: normalizeWallpaperSurface(obj.surface),
  }
}

export function resolveActiveWallpaper(settings: WallpaperSettings): WallpaperPreset | null {
  if (!settings.enabled) return null
  return settings.presets.find(item => item.id === settings.activeId) ?? settings.presets[0] ?? null
}
