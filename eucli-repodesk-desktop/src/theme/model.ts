import { assertSafeColorValue } from './colorMath.ts'
import {
  BASE_COLOR_KEYS,
  BUILTIN_COLOR_THEME_IDS,
  COLOR_THEME_BUILTIN_PRESETS,
  DEFAULT_COLOR_THEME_PRESET,
  type BaseColors,
  type ColorThemeMode,
  type ColorThemePreset,
} from './presets.ts'

export type ColorThemeSettings = {
  activePresetId: string
  customPresets: ColorThemePreset[]
}

export type ColorThemeDraft = {
  activePresetId: string
  presets: ColorThemePreset[]
}

function cleanText(value: unknown, maxLength: number): string {
  return String(value ?? '').trim().replace(/\s+/g, ' ').slice(0, maxLength)
}

function normalizePresetId(value: unknown, fallbackId: string): string {
  const raw = String(value ?? '').trim().toLowerCase()
  const cleaned = raw.replace(/[^a-z0-9_-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 60)
  return cleaned || fallbackId
}

export function clonePreset(preset: ColorThemePreset): ColorThemePreset {
  return {
    ...preset,
    baseColors: { ...preset.baseColors },
  }
}

export function createThemePresetId(): string {
  return `custom-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`
}

export function normalizeColorThemePreset(raw: unknown, fallbackId: string): ColorThemePreset {
  if (!raw || typeof raw !== 'object') throw new Error('配色预设必须是对象')
  const obj = raw as Record<string, unknown>
  const name = cleanText(obj.name, 40)
  if (!name) throw new Error('配色预设缺少 name')

  const mode: ColorThemeMode = String(obj.mode ?? 'light').trim() === 'dark' ? 'dark' : 'light'
  if (!obj.baseColors || typeof obj.baseColors !== 'object') {
    throw new Error('配色预设缺少 baseColors')
  }
  const baseRaw = obj.baseColors as Record<string, unknown>
  const baseColors = {} as BaseColors
  for (const key of BASE_COLOR_KEYS) {
    if (typeof baseRaw[key] !== 'string') {
      throw new Error(`baseColors.${key} 必须是字符串`)
    }
    baseColors[key] = assertSafeColorValue(baseRaw[key], `baseColors.${key}`)
  }

  return {
    id: normalizePresetId(obj.id, fallbackId),
    name,
    description: cleanText(obj.description, 120),
    mode,
    baseColors,
  }
}

export function defaultColorThemeSettings(): ColorThemeSettings {
  return {
    activePresetId: DEFAULT_COLOR_THEME_PRESET.id,
    customPresets: [],
  }
}

export function normalizeColorThemeSettings(raw: unknown): ColorThemeSettings {
  const obj = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  const rawList = Array.isArray(obj.customPresets)
    ? obj.customPresets
    : Array.isArray(obj.importedPresets)
      ? obj.importedPresets
      : []

  const seen = new Set<string>(BUILTIN_COLOR_THEME_IDS)
  const customPresets: ColorThemePreset[] = []
  rawList.forEach((item, index) => {
    try {
      const normalized = normalizeColorThemePreset(item, `custom-${index + 1}`)
      let id = normalized.id
      if (seen.has(id)) id = `custom-${index + 1}`
      if (seen.has(id)) return
      seen.add(id)
      customPresets.push({ ...normalized, id })
    } catch {
      // 跳过损坏的单条自定义预设，不影响默认内置预设正常加载
    }
  })

  const activePresetId = String(obj.activePresetId ?? '').trim()
  return {
    activePresetId: seen.has(activePresetId) ? activePresetId : DEFAULT_COLOR_THEME_PRESET.id,
    customPresets,
  }
}

export function listColorThemePresets(settings: unknown): ColorThemePreset[] {
  const normalized = normalizeColorThemeSettings(settings)
  return [
    ...COLOR_THEME_BUILTIN_PRESETS.map(clonePreset),
    ...normalized.customPresets.map(clonePreset),
  ]
}

export function resolveColorThemePreset(settings: unknown): ColorThemePreset {
  const normalized = normalizeColorThemeSettings(settings)
  const found =
    COLOR_THEME_BUILTIN_PRESETS.find(preset => preset.id === normalized.activePresetId) ||
    normalized.customPresets.find(preset => preset.id === normalized.activePresetId)
  return clonePreset(found ?? DEFAULT_COLOR_THEME_PRESET)
}

export function colorThemePresetsEqual(
  a: ColorThemePreset | null | undefined,
  b: ColorThemePreset | null | undefined,
): boolean {
  if (a === b) return true
  if (!a || !b) return false
  if (a.id !== b.id || a.name !== b.name || a.description !== b.description || a.mode !== b.mode) {
    return false
  }
  return BASE_COLOR_KEYS.every(key => a.baseColors[key] === b.baseColors[key])
}

export function cloneColorThemeDraft(settings: unknown): ColorThemeDraft {
  const normalized = normalizeColorThemeSettings(settings)
  return {
    activePresetId: normalized.activePresetId,
    presets: listColorThemePresets(normalized),
  }
}

export function isColorThemePresetDirty(
  settings: unknown,
  draft: ColorThemeDraft | null | undefined,
  presetId: string,
): boolean {
  if (!draft) return false
  const candidate = draft.presets.find(item => item.id === presetId)
  if (!candidate) return false
  const original = listColorThemePresets(settings).find(item => item.id === candidate.id)
  return !original || !colorThemePresetsEqual(original, candidate)
}

export function resolveColorThemePreview(
  settings: unknown,
  draft: ColorThemeDraft | null | undefined,
): ColorThemePreset {
  if (draft) {
    const found = draft.presets.find(item => item.id === draft.activePresetId)
    if (found) return found
  }
  return resolveColorThemePreset(settings)
}

export function uniqueColorThemePresetName(baseName: string, usedNames: ReadonlySet<string>): string {
  const base = cleanText(baseName, 40) || '未命名配色'
  if (!usedNames.has(base)) return base
  for (let index = 2; index < 1000; index += 1) {
    const candidate = cleanText(`${base} ${index}`, 40)
    if (!usedNames.has(candidate)) return candidate
  }
  return cleanText(`${base} ${Date.now()}`, 40)
}

function upsertMaterializedPreset(args: {
  normalizedTarget: ColorThemePreset
  targetId: string
  original: ColorThemePreset | undefined
  nextCustom: ColorThemePreset[]
  makeId: () => string
}): ColorThemePreset {
  const { normalizedTarget, targetId, original, nextCustom, makeId } = args
  const usedNames = new Set<string>([
    ...COLOR_THEME_BUILTIN_PRESETS.map(item => item.name),
    ...nextCustom.map(item => item.name),
  ])
  if (!original) {
    const created: ColorThemePreset = {
      ...normalizedTarget,
      id: makeId(),
      name: uniqueColorThemePresetName(normalizedTarget.name, usedNames),
    }
    nextCustom.push(created)
    return created
  }
  if (BUILTIN_COLOR_THEME_IDS.has(targetId)) {
    const copied: ColorThemePreset = {
      ...normalizedTarget,
      id: makeId(),
      name: uniqueColorThemePresetName(`${normalizedTarget.name} 副本`, usedNames),
    }
    nextCustom.push(copied)
    return copied
  }
  const updated: ColorThemePreset = {
    ...normalizedTarget,
    id: targetId,
    name: cleanText(normalizedTarget.name, 40) || original.name,
  }
  const idx = nextCustom.findIndex(item => item.id === targetId)
  if (idx >= 0) nextCustom[idx] = updated
  else nextCustom.push(updated)
  return updated
}

function mergeUnrelatedDirtyDrafts(
  nextDraft: ColorThemeDraft,
  draft: ColorThemeDraft,
  baseList: ColorThemePreset[],
  savedTargetId: string,
): void {
  for (const preset of draft.presets) {
    if (preset.id === savedTargetId) continue
    const origin = baseList.find(item => item.id === preset.id)
    if (origin && colorThemePresetsEqual(origin, preset)) continue
    const idx = nextDraft.presets.findIndex(item => item.id === preset.id)
    if (idx >= 0) nextDraft.presets[idx] = clonePreset(preset)
    else nextDraft.presets.push(clonePreset(preset))
  }
}

export function materializeColorThemePreset(
  settings: unknown,
  draft: ColorThemeDraft,
  presetId: string,
  makeId: () => string = createThemePresetId,
): { settings: ColorThemeSettings; draft: ColorThemeDraft; savedPreset: ColorThemePreset } | null {
  const base = normalizeColorThemeSettings(settings)
  const baseList = listColorThemePresets(base)
  const target = draft.presets.find(item => item.id === presetId)
  if (!target) return null
  const original = baseList.find(item => item.id === target.id)
  if (original && colorThemePresetsEqual(original, target)) return null

  const nextCustom = base.customPresets.map(clonePreset)
  const savedPreset = upsertMaterializedPreset({
    normalizedTarget: normalizeColorThemePreset(target, target.id),
    targetId: target.id,
    original,
    nextCustom,
    makeId,
  })

  const wasActive = base.activePresetId === target.id || draft.activePresetId === target.id
  const nextSettings = normalizeColorThemeSettings({
    activePresetId: wasActive ? savedPreset.id : base.activePresetId,
    customPresets: nextCustom,
  })

  const nextDraft = cloneColorThemeDraft(nextSettings)
  mergeUnrelatedDirtyDrafts(nextDraft, draft, baseList, target.id)
  nextDraft.activePresetId = draft.activePresetId === target.id ? savedPreset.id : draft.activePresetId
  return { settings: nextSettings, draft: nextDraft, savedPreset }
}

export function removeCustomColorThemePreset(
  settings: unknown,
  presetId: string,
): ColorThemeSettings {
  const base = normalizeColorThemeSettings(settings)
  if (BUILTIN_COLOR_THEME_IDS.has(presetId)) return base
  const remaining = base.customPresets.filter(item => item.id !== presetId)
  return normalizeColorThemeSettings({
    activePresetId: base.activePresetId === presetId ? DEFAULT_COLOR_THEME_PRESET.id : base.activePresetId,
    customPresets: remaining,
  })
}

export function serializeColorThemePreset(preset: ColorThemePreset): string {
  return JSON.stringify(
    {
      id: preset.id,
      name: preset.name,
      description: preset.description,
      mode: preset.mode,
      baseColors: preset.baseColors,
    },
    null,
    2,
  )
}

export function parseColorThemePresetImport(
  jsonText: string,
  makeId: () => string = createThemePresetId,
): ColorThemePreset[] {
  let parsed: unknown
  try {
    parsed = JSON.parse(jsonText)
  } catch {
    throw new Error('导入失败：JSON 格式不正确')
  }
  const source = Array.isArray(parsed)
    ? parsed
    : parsed && typeof parsed === 'object' && Array.isArray((parsed as { presets?: unknown }).presets)
      ? ((parsed as { presets: unknown[] }).presets)
      : [parsed]
  if (source.length === 0) throw new Error('导入失败：未找到配色预设')
  return source.map((item, index) => normalizeColorThemePreset(item, `${makeId()}-${index + 1}`))
}
