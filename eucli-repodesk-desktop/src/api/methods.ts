import type {
  AppearanceSettings,
  BrowsePreferencesDoc,
  ConnectionMode,
  ConnectionView,
  OpenFolderResult,
  WallpaperReadResult,
  WallpaperWriteResult,
} from './console.ts'
import type {
  FilePreview,
  FileSaveResult,
  FileScope,
  FileTree,
  GitChanges,
  GitCommitDetail,
  GitFilePair,
  GitFilesResult,
  GitLogPage,
  GitTargetList,
  GitWorktreeStatus,
  Ping,
  Registration,
  Status,
} from './types.ts'

type None = Record<string, never>
type SpaceArg = { space: string }
type RepoArg = SpaceArg & { repo?: string }

/** 控制台后台的方法表：与 eucli-repodesk/internal/console/methods.go 及 gitview.go 逐条一致。 */
export type Methods = {
  'connection.get': { params: None; result: ConnectionView }
  'connection.save': {
    params: { mode?: ConnectionMode; server?: string; key?: string }
    result: ConnectionView
  }
  'appearance.get': { params: None; result: AppearanceSettings }
  'appearance.save': {
    params: { theme?: unknown; wallpaper?: unknown }
    result: AppearanceSettings
  }
  'preferences.get': { params: None; result: BrowsePreferencesDoc }
  'preferences.save': {
    params: { defaults?: unknown; spaces?: unknown }
    result: BrowsePreferencesDoc
  }
  'wallpaper.read': { params: { relPath: string }; result: WallpaperReadResult }
  'wallpaper.write': {
    params: { relPath: string; dataUrl: string }
    result: WallpaperWriteResult
  }
  'wallpaper.delete': { params: { relPath: string }; result: WallpaperWriteResult }
  'server.ping': { params: None; result: Ping }
  'spaces.list': { params: None; result: Registration[] }
  'spaces.register': { params: { path: string }; result: Registration }
  'spaces.reorder': { params: { ids: string[] }; result: Registration[] }
  'spaces.setIcon': { params: { space: string; iconSvg: string }; result: Registration }
  'spaces.clearIcon': { params: SpaceArg; result: Registration }
  'spaces.openFolder': { params: SpaceArg; result: OpenFolderResult }
  'spaces.unregister': { params: SpaceArg; result: Record<string, never> }
  'spaces.status': { params: SpaceArg; result: Status }
  'gitview.targets': { params: RepoArg; result: GitTargetList }
  'gitview.log': {
    params: RepoArg & { target?: string; skip?: number; limit?: number }
    result: GitLogPage
  }
  'gitview.commit': { params: RepoArg & { commit: string }; result: GitCommitDetail }
  'gitview.status': { params: RepoArg & { target: string }; result: GitWorktreeStatus }
  'gitview.file': {
    params: RepoArg & {
      side: 'commit' | 'staged' | 'unstaged'
      target?: string
      commit?: string
      path: string
      oldPath?: string
    }
    result: GitFilePair
  }
  'gitview.files': {
    params: RepoArg & {
      side: 'commit' | 'staged' | 'unstaged'
      target?: string
      commit?: string
      items: { path: string; oldPath?: string }[]
    }
    result: GitFilesResult
  }
  'gitview.changes': { params: RepoArg & { target: string; since?: number }; result: GitChanges }
  'files.tree': {
    params: RepoArg & { scope: FileScope; target?: string; path?: string; includeIgnored?: boolean }
    result: FileTree
  }
  'files.content': {
    params: RepoArg & { scope: FileScope; target?: string; path: string }
    result: FilePreview
  }
  'files.changes': {
    params: RepoArg & { scope: FileScope; target?: string; since?: number }
    result: GitChanges
  }
  'files.save': {
    params: RepoArg & {
      scope: FileScope
      target?: string
      path: string
      content: string
      expectedHash?: string
      force?: boolean
    }
    result: FileSaveResult
  }
}

export type MethodName = keyof Methods
export type Call = <M extends MethodName>(method: M, params: Methods[M]['params']) => Promise<Methods[M]['result']>
