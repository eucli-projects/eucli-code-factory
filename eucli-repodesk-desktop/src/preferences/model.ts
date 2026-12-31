import {
  type FileBrowseMode,
  normalizeDirPath,
} from '../pages/space/files/fileDrilldownModel.ts'
import { type DiffLayoutMode, parseDiffLayoutMode } from '../pages/space/git/diffLayoutModel.ts'

export type { DiffLayoutMode }
export type GitViewMode = 'changes' | 'history'

/** 全局默认浏览设置：所有未单独覆盖对应项的仓库均自动继承。 */
export type GlobalSpaceDefaults = {
  includeIgnored: boolean
  browseMode: FileBrowseMode
  gitMode: GitViewMode
  diffLayout: DiffLayoutMode
  wordWrap: boolean
}

/** 单个仓库/目录的独立记忆：缺省字段表示跟随全局默认。 */
export type SpaceMemory = {
  includeIgnored?: boolean
  browseMode?: FileBrowseMode
  gitMode?: GitViewMode
  diffLayout?: DiffLayoutMode
  wordWrap?: boolean
  fileViewChoice?: string
  drilldownDir?: string
  selectedRepoId?: string
  gitTarget?: string
  updatedAt?: string
}

export type SpaceMemoryPatch = Partial<Omit<SpaceMemory, 'updatedAt'>>

export type BrowsePreferencesModel = {
  defaults: GlobalSpaceDefaults
  spaces: Record<string, SpaceMemory>
}

export type SpaceOverrideFlags = {
  includeIgnored: boolean
  browseMode: boolean
  gitMode: boolean
  diffLayout: boolean
  wordWrap: boolean
}

export type ResolvedSpacePreferences = {
  includeIgnored: boolean
  browseMode: FileBrowseMode
  gitMode: GitViewMode
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  fileViewChoice: string
  drilldownDir: string
  selectedRepoId: string
  gitTarget: string
  overrides: SpaceOverrideFlags
  hasOverrides: boolean
  defaults: GlobalSpaceDefaults
}

export const MAX_REMEMBERED_SPACES = 500
const LEGACY_BROWSE_MODE_KEY = 'eucli-repodesk.files.browseMode'

export function defaultGlobalSpaceDefaults(): GlobalSpaceDefaults {
  return {
    includeIgnored: false,
    browseMode: 'tree',
    gitMode: 'changes',
    diffLayout: 'unified',
    wordWrap: true,
  }
}

export function defaultBrowsePreferences(): BrowsePreferencesModel {
  return {
    defaults: defaultGlobalSpaceDefaults(),
    spaces: {},
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function parseBrowseModeOpt(value: unknown): FileBrowseMode | undefined {
  if (value === 'tree' || value === 'drilldown') return value
  return undefined
}

function parseGitModeOpt(value: unknown): GitViewMode | undefined {
  if (value === 'changes' || value === 'history') return value
  return undefined
}

function parseNonEmptyString(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined
  const trimmed = value.trim()
  return trimmed.length > 0 ? trimmed : undefined
}

function parseRawNonEmptyString(value: unknown): string | undefined {
  if (typeof value !== 'string' || value.length === 0) return undefined
  return value
}

function normalizeGlobalDefaults(raw: unknown, legacyBrowseMode?: FileBrowseMode): GlobalSpaceDefaults {
  const base = defaultGlobalSpaceDefaults()
  if (!isRecord(raw)) {
    return legacyBrowseMode ? { ...base, browseMode: legacyBrowseMode } : base
  }
  return {
    includeIgnored: typeof raw.includeIgnored === 'boolean' ? raw.includeIgnored : base.includeIgnored,
    browseMode: parseBrowseModeOpt(raw.browseMode) ?? base.browseMode,
    gitMode: parseGitModeOpt(raw.gitMode) ?? base.gitMode,
    diffLayout: parseDiffLayoutMode(raw.diffLayout) ?? base.diffLayout,
    wordWrap: typeof raw.wordWrap === 'boolean' ? raw.wordWrap : base.wordWrap,
  }
}

function hasAnyMemoryField(mem: SpaceMemory): boolean {
  return (
    mem.includeIgnored !== undefined ||
    mem.browseMode !== undefined ||
    mem.gitMode !== undefined ||
    mem.diffLayout !== undefined ||
    mem.wordWrap !== undefined ||
    mem.fileViewChoice !== undefined ||
    mem.drilldownDir !== undefined ||
    mem.selectedRepoId !== undefined ||
    mem.gitTarget !== undefined
  )
}

function normalizeSpaceMemory(raw: unknown): SpaceMemory | undefined {
  if (!isRecord(raw)) return undefined
  const mem: SpaceMemory = {}
  if (typeof raw.includeIgnored === 'boolean') mem.includeIgnored = raw.includeIgnored
  const browseMode = parseBrowseModeOpt(raw.browseMode)
  if (browseMode) mem.browseMode = browseMode
  const gitMode = parseGitModeOpt(raw.gitMode)
  if (gitMode) mem.gitMode = gitMode
  const diffLayout = parseDiffLayoutMode(raw.diffLayout)
  if (diffLayout) mem.diffLayout = diffLayout
  if (typeof raw.wordWrap === 'boolean') mem.wordWrap = raw.wordWrap
  const fileViewChoice = parseRawNonEmptyString(raw.fileViewChoice)
  if (fileViewChoice) mem.fileViewChoice = fileViewChoice
  if (typeof raw.drilldownDir === 'string') {
    const normalizedDir = normalizeDirPath(raw.drilldownDir)
    if (normalizedDir) mem.drilldownDir = normalizedDir
  }
  const selectedRepoId = parseNonEmptyString(raw.selectedRepoId)
  if (selectedRepoId) mem.selectedRepoId = selectedRepoId
  const gitTarget = parseNonEmptyString(raw.gitTarget)
  if (gitTarget) mem.gitTarget = gitTarget
  if (!hasAnyMemoryField(mem)) return undefined
  const updatedAt = parseNonEmptyString(raw.updatedAt)
  if (updatedAt) mem.updatedAt = updatedAt
  return mem
}

function getOwnSpaceMemory(spaces: Record<string, SpaceMemory>, spaceId: string): SpaceMemory | undefined {
  return Object.prototype.hasOwnProperty.call(spaces, spaceId) ? spaces[spaceId] : undefined
}

function setOwnSpaceMemory(spaces: Record<string, SpaceMemory>, spaceId: string, mem: SpaceMemory): void {
  Object.defineProperty(spaces, spaceId, {
    value: mem,
    enumerable: true,
    writable: true,
    configurable: true,
  })
}

function cloneSpacesMap(spaces: Record<string, SpaceMemory>): Record<string, SpaceMemory> {
  const next: Record<string, SpaceMemory> = {}
  for (const [key, value] of Object.entries(spaces)) {
    setOwnSpaceMemory(next, key, value)
  }
  return next
}

function capSpacesMap(spaces: Record<string, SpaceMemory>): Record<string, SpaceMemory> {
  const entries = Object.entries(spaces)
  if (entries.length <= MAX_REMEMBERED_SPACES) return spaces
  entries.sort((a, b) => (b[1].updatedAt ?? '').localeCompare(a[1].updatedAt ?? ''))
  const capped: Record<string, SpaceMemory> = {}
  for (const [key, value] of entries.slice(0, MAX_REMEMBERED_SPACES)) {
    setOwnSpaceMemory(capped, key, value)
  }
  return capped
}

/** 宽容规范化来自后端文档或旧版的浏览偏好模型；永不因残缺数据抛错。 */
export function normalizeBrowsePreferences(
  raw: unknown,
  legacyBrowseMode?: FileBrowseMode,
): BrowsePreferencesModel {
  if (!isRecord(raw)) {
    return {
      defaults: normalizeGlobalDefaults(undefined, legacyBrowseMode),
      spaces: {},
    }
  }
  const defaults = normalizeGlobalDefaults(raw.defaults, legacyBrowseMode)
  const spaces: Record<string, SpaceMemory> = {}
  if (isRecord(raw.spaces)) {
    for (const [spaceId, entry] of Object.entries(raw.spaces)) {
      const cleanId = spaceId.trim()
      if (!cleanId) continue
      const normalized = normalizeSpaceMemory(entry)
      if (normalized) setOwnSpaceMemory(spaces, cleanId, normalized)
    }
  }
  return { defaults, spaces: capSpacesMap(spaces) }
}

/** 读旧写新迁移辅助：仅在旧版浏览器本地缓存留存浏览模式时读取一次。 */
export function readLegacyLocalBrowseMode(): FileBrowseMode | undefined {
  try {
    const raw = window.localStorage.getItem(LEGACY_BROWSE_MODE_KEY)
    return parseBrowseModeOpt(raw)
  } catch {
    return undefined
  }
}

function buildOverrideFlags(mem: SpaceMemory | undefined): SpaceOverrideFlags {
  return {
    includeIgnored: mem?.includeIgnored !== undefined,
    browseMode: mem?.browseMode !== undefined,
    gitMode: mem?.gitMode !== undefined,
    diffLayout: mem?.diffLayout !== undefined,
    wordWrap: mem?.wordWrap !== undefined,
  }
}

/** 计算单个仓库当前生效的浏览配置：单仓库有显式记忆时取单仓库值，否则自动跟随全局默认。 */
export function resolveSpacePreferences(
  prefs: BrowsePreferencesModel,
  spaceId: string,
): ResolvedSpacePreferences {
  const mem = getOwnSpaceMemory(prefs.spaces, spaceId)
  const overrides = buildOverrideFlags(mem)
  return {
    includeIgnored: mem?.includeIgnored ?? prefs.defaults.includeIgnored,
    browseMode: mem?.browseMode ?? prefs.defaults.browseMode,
    gitMode: mem?.gitMode ?? prefs.defaults.gitMode,
    diffLayout: mem?.diffLayout ?? prefs.defaults.diffLayout,
    wordWrap: mem?.wordWrap ?? prefs.defaults.wordWrap,
    fileViewChoice: mem?.fileViewChoice ?? '',
    drilldownDir: mem?.drilldownDir ?? '',
    selectedRepoId: mem?.selectedRepoId ?? '',
    gitTarget: mem?.gitTarget ?? '',
    overrides,
    hasOverrides: hasSpaceDefaultOverrides(mem),
    defaults: prefs.defaults,
  }
}

/** 更新全局默认浏览偏好；已单独自定义的仓库保持独立记忆不受影响。 */
export function updateGlobalDefaults(
  prefs: BrowsePreferencesModel,
  patch: Partial<GlobalSpaceDefaults>,
): BrowsePreferencesModel {
  return {
    defaults: normalizeGlobalDefaults({ ...prefs.defaults, ...patch }),
    spaces: prefs.spaces,
  }
}

function applySpacePatchField(next: SpaceMemory, patch: SpaceMemoryPatch): void {
  if ('includeIgnored' in patch) next.includeIgnored = patch.includeIgnored
  if ('browseMode' in patch) next.browseMode = patch.browseMode
  if ('gitMode' in patch) next.gitMode = patch.gitMode
  if ('diffLayout' in patch) next.diffLayout = patch.diffLayout
  if ('wordWrap' in patch) next.wordWrap = patch.wordWrap
  if ('fileViewChoice' in patch) next.fileViewChoice = patch.fileViewChoice || undefined
  if ('drilldownDir' in patch) {
    const dir = patch.drilldownDir ? normalizeDirPath(patch.drilldownDir) : ''
    next.drilldownDir = dir || undefined
  }
  if ('selectedRepoId' in patch) next.selectedRepoId = patch.selectedRepoId?.trim() || undefined
  if ('gitTarget' in patch) next.gitTarget = patch.gitTarget?.trim() || undefined
}

/** 增量写入单个仓库的独立记忆；当字段被清空导致该仓库无记忆时自动回收条目。 */
export function updateSpaceMemory(
  prefs: BrowsePreferencesModel,
  spaceId: string,
  patch: SpaceMemoryPatch,
  nowIso = new Date().toISOString(),
): BrowsePreferencesModel {
  const cleanId = spaceId.trim()
  if (!cleanId) return prefs
  const nextEntry: SpaceMemory = { ...(getOwnSpaceMemory(prefs.spaces, cleanId) ?? {}) }
  applySpacePatchField(nextEntry, patch)
  const normalized = normalizeSpaceMemory({ ...nextEntry, updatedAt: nowIso })
  const nextSpaces = cloneSpacesMap(prefs.spaces)
  if (normalized) {
    setOwnSpaceMemory(nextSpaces, cleanId, normalized)
  } else {
    delete nextSpaces[cleanId]
  }
  return {
    defaults: prefs.defaults,
    spaces: capSpacesMap(nextSpaces),
  }
}

function stripDefaultOverrides(mem: SpaceMemory): SpaceMemory | undefined {
  const rest: SpaceMemory = { ...mem }
  delete rest.includeIgnored
  delete rest.browseMode
  delete rest.gitMode
  delete rest.diffLayout
  delete rest.wordWrap
  return normalizeSpaceMemory(rest)
}

/** 清除单个仓库对全局默认项的覆盖，使其重新跟随全局默认设置。 */
export function resetSpaceOverrides(
  prefs: BrowsePreferencesModel,
  spaceId: string,
): BrowsePreferencesModel {
  const current = getOwnSpaceMemory(prefs.spaces, spaceId)
  if (!current) return prefs
  const nextSpaces = cloneSpacesMap(prefs.spaces)
  const cleaned = stripDefaultOverrides(current)
  if (cleaned) setOwnSpaceMemory(nextSpaces, spaceId, cleaned)
  else delete nextSpaces[spaceId]
  return { defaults: prefs.defaults, spaces: nextSpaces }
}

/** 清除全部仓库对全局默认项的覆盖，让所有仓库立即跟随全局默认。 */
export function resetAllSpaceOverrides(prefs: BrowsePreferencesModel): BrowsePreferencesModel {
  const nextSpaces: Record<string, SpaceMemory> = {}
  for (const [spaceId, mem] of Object.entries(prefs.spaces)) {
    const cleaned = stripDefaultOverrides(mem)
    if (cleaned) setOwnSpaceMemory(nextSpaces, spaceId, cleaned)
  }
  return { defaults: prefs.defaults, spaces: nextSpaces }
}

/** 清空全部单仓库独立记忆（包含覆盖项与上次浏览位置），同时保留全局默认设置。 */
export function clearAllSpaceMemories(prefs: BrowsePreferencesModel): BrowsePreferencesModel {
  return { defaults: prefs.defaults, spaces: {} }
}

export function hasSpaceDefaultOverrides(mem: SpaceMemory | undefined): boolean {
  if (!mem) return false
  return (
    mem.includeIgnored !== undefined ||
    mem.browseMode !== undefined ||
    mem.gitMode !== undefined ||
    mem.diffLayout !== undefined ||
    mem.wordWrap !== undefined
  )
}

export function countSpacesWithOverrides(prefs: BrowsePreferencesModel): number {
  let count = 0
  for (const mem of Object.values(prefs.spaces)) {
    if (hasSpaceDefaultOverrides(mem)) count += 1
  }
  return count
}

export function countRememberedSpaces(prefs: BrowsePreferencesModel): number {
  return Object.keys(prefs.spaces).length
}
