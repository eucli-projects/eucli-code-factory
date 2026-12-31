import rawManifest from 'material-icon-theme/dist/material-icons.json' with { type: 'json' }

export type FileIconThemeMode = 'light' | 'dark'
export type FileIconEntryKind = 'file' | 'dir' | 'symlink' | 'submodule'

export type ResolvedFileIcon = {
  iconId: string
  svgStem: string
}

type IconTable = Record<string, string>

type ManifestLightOverrides = {
  fileNames?: IconTable
  fileExtensions?: IconTable
  folderNames?: IconTable
  folderNamesExpanded?: IconTable
}

type MaterialIconsManifest = {
  file: string
  folder: string
  folderExpanded: string
  fileNames?: IconTable
  fileExtensions?: IconTable
  folderNames?: IconTable
  folderNamesExpanded?: IconTable
  light?: ManifestLightOverrides
  iconDefinitions: Record<string, { iconPath: string }>
}

const manifest = rawManifest as unknown as MaterialIconsManifest

/** 官方静态表未逐一列出的无后缀 SSH 私钥名补充映射，复用官方 key 图标。 */
const EXTRA_SECRET_FILENAMES: Readonly<Record<string, string>> = {
  id_rsa: 'key',
  id_ed25519: 'key',
  id_ecdsa: 'key',
  id_dsa: 'key',
}

function ownLookup(table: IconTable | undefined, key: string): string | undefined {
  if (!table || !key) return undefined
  return Object.prototype.hasOwnProperty.call(table, key) ? table[key] : undefined
}

function extractBaseName(input: string): string {
  const normalized = input.replace(/\\/g, '/').replace(/\/+$/, '')
  const slash = normalized.lastIndexOf('/')
  return slash >= 0 ? normalized.slice(slash + 1) : normalized
}

function stemFromIconPath(iconPath: string): string {
  const lastSlash = iconPath.lastIndexOf('/')
  const fileName = lastSlash >= 0 ? iconPath.slice(lastSlash + 1) : iconPath
  return fileName.endsWith('.svg') ? fileName.slice(0, -4) : fileName
}

function iconIdToResolved(iconId: string, fallbackId: string): ResolvedFileIcon {
  const def = Object.prototype.hasOwnProperty.call(manifest.iconDefinitions, iconId)
    ? manifest.iconDefinitions[iconId]
    : undefined
  if (def?.iconPath) {
    return { iconId, svgStem: stemFromIconPath(def.iconPath) }
  }
  const fallbackDef = manifest.iconDefinitions[fallbackId]
  return {
    iconId: fallbackId,
    svgStem: fallbackDef?.iconPath ? stemFromIconPath(fallbackDef.iconPath) : fallbackId,
  }
}

function resolveDirectoryIconId(lower: string, expanded: boolean, light: ManifestLightOverrides | undefined): string {
  if (expanded) {
    return (
      ownLookup(light?.folderNamesExpanded, lower) ??
      ownLookup(manifest.folderNamesExpanded, lower) ??
      manifest.folderExpanded
    )
  }
  return ownLookup(light?.folderNames, lower) ?? ownLookup(manifest.folderNames, lower) ?? manifest.folder
}

function resolveFileIconId(lower: string, light: ManifestLightOverrides | undefined): string {
  const byExactName = ownLookup(light?.fileNames, lower) ?? ownLookup(manifest.fileNames, lower)
  if (byExactName) return byExactName

  const parts = lower.split('.')
  for (let i = 1; i < parts.length; i += 1) {
    const ext = parts.slice(i).join('.')
    if (!ext) continue
    const byExt = ownLookup(light?.fileExtensions, ext) ?? ownLookup(manifest.fileExtensions, ext)
    if (byExt) return byExt
  }

  if (lower === '.env' || lower.startsWith('.env.')) return 'tune'
  const extraSecret = ownLookup(EXTRA_SECRET_FILENAMES, lower)
  if (extraSecret) return extraSecret

  return manifest.file
}

/**
 * 按官方 VS Code Material Icon Theme 规则将任意文件/目录条目解析为对应图标标识与 SVG 文件名：
 * 全面免疫原型链保留字，自动跟随浅/深色主题切换 light 变体。
 */
export function resolveFileEntryIcon(input: {
  name: string
  kind: FileIconEntryKind
  expanded?: boolean
  themeMode?: FileIconThemeMode
}): ResolvedFileIcon {
  const { name, kind, expanded = false, themeMode = 'light' } = input
  const lower = extractBaseName(name).toLowerCase()
  const light = themeMode === 'light' ? manifest.light : undefined

  if (kind === 'submodule') {
    const iconId = expanded ? 'folder-git-open' : 'folder-git'
    return iconIdToResolved(iconId, expanded ? manifest.folderExpanded : manifest.folder)
  }
  if (kind === 'dir') {
    const iconId = resolveDirectoryIconId(lower, expanded, light)
    return iconIdToResolved(iconId, expanded ? manifest.folderExpanded : manifest.folder)
  }
  const iconId = resolveFileIconId(lower, light)
  return iconIdToResolved(iconId, manifest.file)
}

/** 将纯 SVG 字符串编码为安全的 UTF-8 Data URI，供 <img> 原生渲染，零 dangerouslySetInnerHTML。 */
export function svgToDataUri(svg: string): string {
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
}

/** 返回 manifest 全部 iconDefinitions 引用到的去重 SVG 文件名，供契约测试校验零断链。 */
export function allReferencedSvgStems(): readonly string[] {
  const stems = new Set<string>()
  for (const key of Object.keys(manifest.iconDefinitions)) {
    const def = manifest.iconDefinitions[key]
    if (def?.iconPath) stems.add(stemFromIconPath(def.iconPath))
  }
  return [...stems]
}
