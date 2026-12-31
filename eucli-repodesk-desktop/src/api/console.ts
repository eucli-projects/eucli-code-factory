/** 控制台连接模式：builtin 为自动托管内置服务器，external 为外部独立服务器。 */
export type ConnectionMode = 'builtin' | 'external'

/** 控制台后台给界面的连接信息；Key 只有打码值。 */
export type ConnectionView = {
  mode: ConnectionMode
  configured: boolean
  builtinAvailable: boolean
  server: string
  keyMasked: string
  externalServer: string
  externalKeyMasked: string
}

/** 桌面端外观持久化文档（主题配色 + 壁纸设置）。 */
export type AppearanceSettings = {
  schemaVersion: number
  dataVersion: number
  theme?: unknown
  wallpaper?: unknown
  updatedAt?: string
}

/** 桌面端全局默认浏览偏好与单仓库级别独立记忆文档。 */
export type BrowsePreferencesDoc = {
  schemaVersion: number
  dataVersion: number
  defaults?: unknown
  spaces?: unknown
  updatedAt?: string
}

export type WallpaperWriteResult = {
  ok: boolean
  relPath: string
}

export type WallpaperReadResult = {
  relPath: string
  dataUrl: string
}

export type OpenFolderResult = {
  ok: boolean
  path: string
}
