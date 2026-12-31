import * as React from 'react'
import type { Call } from '../api/methods.ts'
import { useBackend } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { ConnectionPage } from '../pages/ConnectionPage.tsx'
import { OverviewPage } from '../pages/OverviewPage.tsx'
import { SpacePage } from '../pages/SpacePage.tsx'
import {
  clearAllSpaceMemories,
  defaultBrowsePreferences,
  normalizeBrowsePreferences,
  readLegacyLocalBrowseMode,
  resetAllSpaceOverrides,
  resetSpaceOverrides,
  updateGlobalDefaults,
  updateSpaceMemory,
  type BrowsePreferencesModel,
  type GlobalSpaceDefaults,
  type SpaceMemoryPatch,
} from '../preferences/index.ts'
import type { DataDirStatus, FwLaunchInfo } from '../shell/shell.ts'
import { loadLaunchInfo, shell } from '../shell/shell.ts'
import {
  DEFAULT_COLOR_THEME_PRESET,
  ThemeModeContext,
  ThemeStyle,
  defaultColorThemeSettings,
  normalizeColorThemeSettings,
  resolveColorThemePreview,
  type ColorThemeDraft,
  type ColorThemeSettingsModel,
} from '../theme/index.ts'
import { AsyncButton } from '../ui/AsyncButton.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { useToast } from '../ui/Toast.tsx'
import {
  WallpaperBackdrop,
  defaultWallpaperSettings,
  normalizeWallpaperSettings,
  preloadWallpaperPresets,
  resolveActiveWallpaper,
  useWallpaperSrc,
  type WallpaperSettingsModel,
} from '../wallpaper/index.ts'
import type { Route, SpaceTab } from './route.ts'
import { routeForCommand } from './route.ts'
import { Topbar } from './Topbar.tsx'

/** App 是界面的外框：路由、主题/壁纸、导航与顶栏。 */
export function App(): JSX.Element {
  const backend = useBackend()

  if (backend.phase === 'starting') {
    return (
      <>
        <ThemeStyle preset={DEFAULT_COLOR_THEME_PRESET} />
        <div className="cc-fullscreen">
          <Loading text="正在启动控制台后台" />
        </div>
      </>
    )
  }

  if (backend.phase === 'failed') {
    return (
      <>
        <ThemeStyle preset={DEFAULT_COLOR_THEME_PRESET} />
        <BackendFailure error={backend.error} restart={backend.restart} />
      </>
    )
  }

  return <Shell call={backend.call} />
}

/** BackendFailure 是后台起不来时的全屏错误页。 */
function BackendFailure(props: { error: BackendError; restart: () => Promise<void> }): JSX.Element {
  const { error, restart } = props
  const [status, setStatus] = React.useState<DataDirStatus | undefined>(undefined)

  React.useEffect(() => {
    void (async () => {
      try {
        setStatus(await shell.dataDirStatus())
      } catch {
        setStatus(undefined)
      }
    })()
  }, [])

  const pickDataDir = React.useCallback(async () => {
    const next = await shell.pickDataDir()
    if (next) setStatus(next)
    await restart()
  }, [restart])

  return (
    <div className="cc-fullscreen">
      <div className="cc-failure">
        <ErrorBanner error={error} onRetry={() => void restart().catch(() => {})} />
        <dl className="cc-failure__dirs">
          <dt>当前数据目录</dt>
          <dd>{status?.dataDir ?? '—'}</dd>
          <dt>默认数据目录</dt>
          <dd>{status?.defaultDataDir ?? '—'}</dd>
          <dt>可写</dt>
          <dd>{status ? (status.writable ? '是' : '否') : '—'}</dd>
          {status?.error ? (
            <>
              <dt>错误</dt>
              <dd>{status.error}</dd>
            </>
          ) : null}
        </dl>
        <div className="cc-failure__actions">
          <AsyncButton variant="primary" onRun={restart}>
            重启后台
          </AsyncButton>
          <AsyncButton onRun={pickDataDir}>选择数据目录</AsyncButton>
        </div>
      </div>
    </div>
  )
}

/** Shell 是后台就绪后的界面外框。 */
function Shell(props: { call: Call }): JSX.Element {
  const { call } = props
  const toast = useToast()
  const [route, setRoute] = React.useState<Route>({ page: 'overview' })
  const [launchInfo, setLaunchInfo] = React.useState<FwLaunchInfo>({
    launched: false,
    standalone: true,
    mode: 'standalone',
  })
  const [status, setStatus] = React.useState<DataDirStatus | undefined>(undefined)
  // 连接设置保存成功后自增，让连接状态重新取一次。
  const [connectionVersion, setConnectionVersion] = React.useState(0)
  // 仓库详情页上报的名称，供顶栏显示。
  const [spaceTitle, setSpaceTitle] = React.useState<string | undefined>(undefined)
  // 顶栏仓库搜索关键字：全局常驻，任意页面输入即切回总览页过滤。
  const [searchQuery, setSearchQuery] = React.useState('')

  // 颜色主题与壁纸设置（持久化于数据目录 appearance.json + wallpapers/）。
  const [themeSettings, setThemeSettings] = React.useState<ColorThemeSettingsModel>(() =>
    defaultColorThemeSettings(),
  )
  const [themeDraft, setThemeDraft] = React.useState<ColorThemeDraft | null>(null)
  const [wallpaperSettings, setWallpaperSettings] = React.useState<WallpaperSettingsModel>(() =>
    defaultWallpaperSettings(),
  )
  const [appearanceBusy, setAppearanceBusy] = React.useState(false)

  // 全局默认浏览偏好与单仓库独立记忆（持久化于数据目录 preferences.json）。
  const [browsePrefs, setBrowsePrefs] = React.useState<BrowsePreferencesModel>(() =>
    defaultBrowsePreferences(),
  )
  const browsePrefsRef = React.useRef(browsePrefs)
  browsePrefsRef.current = browsePrefs
  const prefsSaveQueueRef = React.useRef<Promise<void>>(Promise.resolve())

  const navigate = React.useCallback((next: Route) => setRoute(next), [])
  const navigateRef = React.useRef(navigate)
  navigateRef.current = navigate
  const routeRef = React.useRef(route)
  routeRef.current = route
  const callRef = React.useRef(call)
  callRef.current = call

  // 挂载：通知壳界面已就绪（一次），取启动信息、初始命令与外观设置。
  const readyRef = React.useRef(false)
  React.useEffect(() => {
    if (readyRef.current) return
    readyRef.current = true
    void shell.appReady().catch(() => {})
  }, [])

  React.useEffect(() => {
    let cancelled = false
    void (async () => {
      const [info, command, appearance, prefsDoc] = await Promise.all([
        loadLaunchInfo(),
        shell.initialCommand().catch(() => null),
        callRef.current('appearance.get', {}).catch(() => null),
        callRef.current('preferences.get', {}).catch(() => null),
      ])
      if (cancelled) return
      setLaunchInfo(info)
      const normalizedPrefs = normalizeBrowsePreferences(prefsDoc, readLegacyLocalBrowseMode())
      browsePrefsRef.current = normalizedPrefs
      setBrowsePrefs(normalizedPrefs)
      const initial = command ? routeForCommand(command) : undefined
      if (initial) navigateRef.current(initial)
      if (appearance) {
        setThemeSettings(normalizeColorThemeSettings(appearance.theme))
        const normalizedWp = normalizeWallpaperSettings(appearance.wallpaper)
        setWallpaperSettings(normalizedWp)
        preloadWallpaperPresets(callRef.current, normalizedWp.presets)
      }
      try {
        setStatus(await shell.dataDirStatus())
      } catch {
        setStatus(undefined)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [])

  React.useEffect(() => {
    let unlisten: (() => void) | null = null
    let cancelled = false
    void shell
      .onCommand(command => {
        const next = routeForCommand(command)
        if (next) navigateRef.current(next)
      })
      .then(off => {
        if (cancelled) off()
        else unlisten = off
      })
      .catch(() => {})
    return () => {
      cancelled = true
      unlisten?.()
    }
  }, [])

  const connection = usePolling(
    () => call('connection.get', {}),
    POLL.connection,
    `connection-${connectionVersion}`,
  )
  const locked = connection.data?.configured === false
  const lockedRef = React.useRef(locked)
  lockedRef.current = locked

  React.useEffect(() => {
    if (locked) setRoute({ page: 'connection' })
  }, [locked])

  const onSearchChange = React.useCallback((next: string) => {
    setSearchQuery(next)
    if (next.trim() !== '' && routeRef.current.page !== 'overview' && !lockedRef.current) {
      navigateRef.current({ page: 'overview' })
    }
  }, [])

  const onConnectionSaved = React.useCallback(() => {
    setConnectionVersion(current => current + 1)
  }, [])

  const onOpenSpace = React.useCallback((spaceId: string, tab: SpaceTab, target?: string) => {
    navigateRef.current({ page: 'space', spaceId, tab, target })
  }, [])

  // 离开仓库详情时清空标题。
  React.useEffect(() => {
    if (route.page !== 'space') setSpaceTitle(undefined)
  }, [route.page])

  const refreshDataDir = React.useCallback(async () => {
    try {
      setStatus(await shell.dataDirStatus())
    } catch {
      setStatus(undefined)
    }
  }, [])

  const onToggleSettings = React.useCallback(() => {
    if (routeRef.current.page === 'connection') {
      if (!lockedRef.current) navigateRef.current({ page: 'overview' })
      return
    }
    navigateRef.current({ page: 'connection' })
  }, [])

  const commitThemeSettings = React.useCallback(
    async (next: ColorThemeSettingsModel, toastMessage: string) => {
      const normalized = normalizeColorThemeSettings(next)
      setThemeSettings(normalized)
      setAppearanceBusy(true)
      try {
        await call('appearance.save', { theme: normalized })
        if (toastMessage) toast.success(toastMessage)
      } catch (error) {
        toast.error(error, '保存配色主题失败')
      } finally {
        setAppearanceBusy(false)
      }
    },
    [call, toast],
  )

  const previewWallpaperSettings = React.useCallback((next: WallpaperSettingsModel) => {
    setWallpaperSettings(normalizeWallpaperSettings(next))
  }, [])

  const commitWallpaperSettings = React.useCallback(
    async (next: WallpaperSettingsModel, toastMessage?: string) => {
      const normalized = normalizeWallpaperSettings(next)
      setWallpaperSettings(normalized)
      preloadWallpaperPresets(call, normalized.presets)
      setAppearanceBusy(true)
      try {
        await call('appearance.save', { wallpaper: normalized })
        if (toastMessage) toast.success(toastMessage)
      } catch (error) {
        toast.error(error, '保存壁纸设置失败')
      } finally {
        setAppearanceBusy(false)
      }
    },
    [call, toast],
  )

  const persistBrowsePrefs = React.useCallback(
    (next: BrowsePreferencesModel, toastMessage?: string): Promise<void> => {
      browsePrefsRef.current = next
      setBrowsePrefs(next)
      const payload = { defaults: next.defaults, spaces: next.spaces }
      const task = prefsSaveQueueRef.current.then(async () => {
        try {
          await call('preferences.save', payload)
          if (toastMessage) toast.success(toastMessage)
        } catch (error) {
          toast.error(error, '保存浏览偏好失败')
        }
      })
      prefsSaveQueueRef.current = task
      return task
    },
    [call, toast],
  )

  const onUpdateGlobalDefaults = React.useCallback(
    (patch: Partial<GlobalSpaceDefaults>, toastMessage?: string) =>
      persistBrowsePrefs(updateGlobalDefaults(browsePrefsRef.current, patch), toastMessage),
    [persistBrowsePrefs],
  )

  const onPatchSpaceMemory = React.useCallback(
    (spaceId: string, patch: SpaceMemoryPatch) => {
      void persistBrowsePrefs(updateSpaceMemory(browsePrefsRef.current, spaceId, patch))
    },
    [persistBrowsePrefs],
  )

  const onResetSpaceOverrides = React.useCallback(
    (spaceId: string) => {
      void persistBrowsePrefs(resetSpaceOverrides(browsePrefsRef.current, spaceId), '已恢复跟随全局默认')
    },
    [persistBrowsePrefs],
  )

  const onResetAllSpaceOverrides = React.useCallback(
    () => persistBrowsePrefs(resetAllSpaceOverrides(browsePrefsRef.current), '全部仓库已恢复跟随全局默认'),
    [persistBrowsePrefs],
  )

  const onClearAllSpaceMemories = React.useCallback(
    () => persistBrowsePrefs(clearAllSpaceMemories(browsePrefsRef.current), '已清空全部单仓库记忆'),
    [persistBrowsePrefs],
  )

  const activeThemePreset = resolveColorThemePreview(themeSettings, themeDraft)
  const activeWallpaper = resolveActiveWallpaper(wallpaperSettings)
  const activeWallpaperSrc = useWallpaperSrc(activeWallpaper)
  const wallpaperActive = Boolean(activeWallpaper && activeWallpaperSrc)
  const shellStyle = {
    '--cc-topbar-live-opacity': `${wallpaperSettings.surface.topbarOpacity}%`,
    '--cc-topbar-live-blur': `${wallpaperSettings.surface.topbarBlur}px`,
  } as React.CSSProperties

  return (
    <ThemeModeContext.Provider value={activeThemePreset.mode}>
      <ThemeStyle preset={activeThemePreset} />
      <div
        className="cc-shell"
        data-wallpaper-active={wallpaperActive ? 'true' : 'false'}
        style={shellStyle}
      >
        <WallpaperBackdrop settings={wallpaperSettings} />
        <Topbar
          location={describeLocation(route, spaceTitle)}
          standalone={launchInfo.standalone}
          searchQuery={searchQuery}
          searchDisabled={locked}
          settingsActive={route.page === 'connection'}
          homeDisabled={locked}
          onGoHome={() => {
            if (!locked) navigate({ page: 'overview' })
          }}
          onSearchChange={onSearchChange}
          onStartDragging={() => shell.startDragging()}
          onToggleSettings={onToggleSettings}
          windowActions={{
            minimize: () => shell.minimizeWindow(),
            toggleMaximize: () => shell.toggleMaximizeWindow(),
            closeToTray: () => shell.hideToTray(),
          }}
        />
        <div className="cc-shell__body">
          <main className={route.page === 'space' ? 'cc-content cc-content--flush' : 'cc-content'}>
            {renderRoute(route, {
              onOpenSpace,
              navigate,
              onConnectionSaved,
              locked,
              status,
              onRefreshDataDir: () => void refreshDataDir(),
              setSpaceTitle,
              searchQuery,
              onClearSearch: () => setSearchQuery(''),
              themeSettings,
              themeDraft,
              wallpaperSettings,
              appearanceBusy,
              onThemeDraftChange: setThemeDraft,
              onCommitThemeSettings: commitThemeSettings,
              onPreviewWallpaperSettings: previewWallpaperSettings,
              onCommitWallpaperSettings: commitWallpaperSettings,
              browsePrefs,
              onUpdateGlobalDefaults,
              onPatchSpaceMemory,
              onResetSpaceOverrides,
              onResetAllSpaceOverrides,
              onClearAllSpaceMemories,
            })}
          </main>
        </div>
      </div>
    </ThemeModeContext.Provider>
  )
}

function renderRoute(
  route: Route,
  ctx: {
    onOpenSpace: (spaceId: string, tab: SpaceTab, target?: string) => void
    navigate: (route: Route) => void
    onConnectionSaved: () => void
    locked: boolean
    status: DataDirStatus | undefined
    onRefreshDataDir: () => void
    setSpaceTitle: (name: string) => void
    searchQuery: string
    onClearSearch: () => void
    themeSettings: ColorThemeSettingsModel
    themeDraft: ColorThemeDraft | null
    wallpaperSettings: WallpaperSettingsModel
    appearanceBusy: boolean
    onThemeDraftChange: (draft: ColorThemeDraft | null) => void
    onCommitThemeSettings: (next: ColorThemeSettingsModel, toastMessage: string) => Promise<void> | void
    onPreviewWallpaperSettings: (next: WallpaperSettingsModel) => void
    onCommitWallpaperSettings: (next: WallpaperSettingsModel, toastMessage?: string) => Promise<void> | void
    browsePrefs: BrowsePreferencesModel
    onUpdateGlobalDefaults: (patch: Partial<GlobalSpaceDefaults>, toastMessage?: string) => Promise<void> | void
    onPatchSpaceMemory: (spaceId: string, patch: SpaceMemoryPatch) => void
    onResetSpaceOverrides: (spaceId: string) => void
    onResetAllSpaceOverrides: () => Promise<void> | void
    onClearAllSpaceMemories: () => Promise<void> | void
  },
): JSX.Element {
  switch (route.page) {
    case 'overview':
      return (
        <OverviewPage
          onOpenSpace={ctx.onOpenSpace}
          searchQuery={ctx.searchQuery}
          onClearSearch={ctx.onClearSearch}
        />
      )
    case 'space':
      return (
        <SpacePage
          key={route.spaceId}
          spaceId={route.spaceId}
          tab={route.tab}
          initialRepo={route.repo}
          initialTarget={route.target}
          browsePrefs={ctx.browsePrefs}
          onPatchSpaceMemory={ctx.onPatchSpaceMemory}
          onResetSpaceOverrides={ctx.onResetSpaceOverrides}
          onTabChange={(tab, target, repo) =>
            ctx.navigate({ page: 'space', spaceId: route.spaceId, tab, repo, target })
          }
          onBack={() => ctx.navigate({ page: 'overview' })}
          onTitle={ctx.setSpaceTitle}
        />
      )
    case 'connection':
      return (
        <ConnectionPage
          onSaved={ctx.onConnectionSaved}
          onBack={ctx.locked ? undefined : () => ctx.navigate({ page: 'overview' })}
          dataDirStatus={ctx.status}
          onDataDirChanged={ctx.onRefreshDataDir}
          themeSettings={ctx.themeSettings}
          themeDraft={ctx.themeDraft}
          wallpaperSettings={ctx.wallpaperSettings}
          appearanceBusy={ctx.appearanceBusy}
          onThemeDraftChange={ctx.onThemeDraftChange}
          onCommitThemeSettings={ctx.onCommitThemeSettings}
          onPreviewWallpaperSettings={ctx.onPreviewWallpaperSettings}
          onCommitWallpaperSettings={ctx.onCommitWallpaperSettings}
          browsePrefs={ctx.browsePrefs}
          onUpdateGlobalDefaults={ctx.onUpdateGlobalDefaults}
          onResetAllSpaceOverrides={ctx.onResetAllSpaceOverrides}
          onClearAllSpaceMemories={ctx.onClearAllSpaceMemories}
        />
      )
  }
}

function describeLocation(route: Route, spaceTitle: string | undefined): string {
  switch (route.page) {
    case 'overview':
      return '总览'
    case 'space':
      return spaceTitle ?? '仓库详情'
    case 'connection':
      return '设置'
  }
}
