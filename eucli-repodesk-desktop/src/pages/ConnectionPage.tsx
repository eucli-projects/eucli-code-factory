import * as React from 'react'
import type { ConnectionMode, ConnectionView } from '../api/console.ts'
import type { Ping } from '../api/types.ts'
import { useBackend, useCall } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { toBackendError } from '../backend/errors.ts'
import { formatTime } from '../format.ts'
import {
  BrowsePreferencesSettings,
  type BrowsePreferencesModel,
  type GlobalSpaceDefaults,
} from '../preferences/index.ts'
import type { DataDirStatus } from '../shell/shell.ts'
import { shell } from '../shell/shell.ts'
import {
  ColorThemeSettings,
  type ColorThemeDraft,
  type ColorThemeSettingsModel,
} from '../theme/index.ts'
import { AsyncButton } from '../ui/AsyncButton.tsx'
import { Badge } from '../ui/Badge.tsx'
import { Button } from '../ui/Button.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { TextField } from '../ui/Field.tsx'
import { Loading } from '../ui/Loading.tsx'
import { Segmented } from '../ui/Segmented.tsx'
import { SettingsTabs, type SettingsTabItem } from '../ui/SettingsTabs.tsx'
import { useToast } from '../ui/Toast.tsx'
import { WallpaperSettings, type WallpaperSettingsModel } from '../wallpaper/index.ts'

export type SettingsTab = 'connection' | 'preferences' | 'theme' | 'wallpaper'

const SETTINGS_TABS: ReadonlyArray<SettingsTabItem<SettingsTab>> = [
  { id: 'connection', label: '连接设置' },
  { id: 'preferences', label: '浏览偏好' },
  { id: 'theme', label: '主题配色' },
  { id: 'wallpaper', label: '壁纸' },
]

const SETTINGS_TAB_TITLES: Record<SettingsTab, string> = {
  connection: '连接设置',
  preferences: '浏览偏好',
  theme: '主题配色',
  wallpaper: '壁纸',
}

export type ConnectionPageProps = {
  onSaved: () => void
  onBack?: () => void
  dataDirStatus: DataDirStatus | undefined
  onDataDirChanged: () => void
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
  onResetAllSpaceOverrides: () => Promise<void> | void
  onClearAllSpaceMemories: () => Promise<void> | void
}

type TestResult =
  | { kind: 'ok'; ping: Ping; at: string }
  | { kind: 'failed'; error: BackendError }

/** ConnectionPage 是统一设置页：默认展示连接设置，并集成完整颜色主题系统与壁纸系统分页。 */
export function ConnectionPage(props: ConnectionPageProps): JSX.Element {
  const {
    onSaved,
    onBack,
    dataDirStatus,
    onDataDirChanged,
    themeSettings,
    themeDraft,
    wallpaperSettings,
    appearanceBusy,
    onThemeDraftChange,
    onCommitThemeSettings,
    onPreviewWallpaperSettings,
    onCommitWallpaperSettings,
    browsePrefs,
    onUpdateGlobalDefaults,
    onResetAllSpaceOverrides,
    onClearAllSpaceMemories,
  } = props
  const call = useCall()
  const toast = useToast()
  const backend = useBackend()
  const backendRestart = backend.restart

  const [activeTab, setActiveTab] = React.useState<SettingsTab>('connection')
  const [view, setView] = React.useState<ConnectionView | undefined>(undefined)
  const [draftMode, setDraftMode] = React.useState<ConnectionMode>('builtin')
  const [draftServer, setDraftServer] = React.useState('')
  const [draftKey, setDraftKey] = React.useState('')
  const [result, setResult] = React.useState<TestResult | undefined>(undefined)

  const applyView = React.useCallback((next: ConnectionView) => {
    setView(next)
    setDraftMode(next.mode)
    setDraftServer(next.externalServer || (next.mode === 'external' ? next.server : ''))
  }, [])

  const load = React.useCallback(async () => {
    const next = await call('connection.get', {})
    applyView(next)
  }, [applyView, call])

  React.useEffect(() => {
    load().catch(error => toast.error(error, '读取当前连接失败'))
  }, [load, toast])

  const ping = React.useCallback(async () => {
    try {
      const info = await call('server.ping', {})
      setResult({ kind: 'ok', ping: info, at: new Date().toISOString() })
      return info
    } catch (error) {
      setResult({ kind: 'failed', error: toBackendError(error) })
      return undefined
    }
  }, [call])

  const switchToBuiltin = React.useCallback(async () => {
    setResult(undefined)
    try {
      const next = await call('connection.save', { mode: 'builtin' })
      applyView(next)
      onSaved()
      toast.success('已切换到内置服务器')
      await ping()
    } catch (error) {
      setResult({ kind: 'failed', error: toBackendError(error) })
      throw error
    }
  }, [applyView, call, onSaved, ping, toast])

  const saveExternalAndTest = React.useCallback(async () => {
    setResult(undefined)
    try {
      const next = await call('connection.save', {
        mode: 'external',
        server: draftServer,
        key: draftKey,
      })
      applyView(next)
      setDraftKey('')
      onSaved()
      toast.success('已保存外部服务器连接')
      await ping()
    } catch (error) {
      setResult({ kind: 'failed', error: toBackendError(error) })
      throw error
    }
  }, [applyView, call, draftKey, draftServer, onSaved, ping, toast])

  const testOnly = React.useCallback(async () => {
    setResult(undefined)
    await ping()
  }, [ping])

  const pickDataDir = React.useCallback(async () => {
    const next = await shell.pickDataDir()
    if (!next) return
    onDataDirChanged()
    await backendRestart()
  }, [backendRestart, onDataDirChanged])

  const restartBackend = React.useCallback(async () => {
    await backendRestart()
    toast.success('后台已重启')
  }, [backendRestart, toast])

  const renderPanel = (tab: SettingsTab, content: React.ReactNode): JSX.Element => (
    <div
      role="tabpanel"
      hidden={activeTab !== tab}
      id={`cc-settings-panel-${tab}`}
      aria-labelledby={`cc-settings-tab-${tab}`}
      className="cc-settings-panel"
    >
      {activeTab === tab ? content : null}
    </div>
  )

  return (
    <section className="cc-page cc-settings-page">
      <header className="cc-page__header">
        <div className="cc-inline">
          {onBack ? (
            <Button variant="ghost" onClick={onBack}>
              ← 总览
            </Button>
          ) : null}
          <h1 className="cc-page__title">{SETTINGS_TAB_TITLES[activeTab]}</h1>
        </div>
        <SettingsTabs
          items={SETTINGS_TABS}
          value={activeTab}
          onChange={setActiveTab}
          ariaLabel="设置分类"
        />
      </header>

      <div className="cc-settings-body">
        {renderPanel(
          'connection',
          <div className="cc-settings-stack">
            <CurrentConnectionPanel view={view} />
            <ServerSourcePanel
              view={view}
              draftMode={draftMode}
              draftServer={draftServer}
              draftKey={draftKey}
              result={result}
              onDraftMode={setDraftMode}
              onDraftServer={setDraftServer}
              onDraftKey={setDraftKey}
              onSwitchToBuiltin={switchToBuiltin}
              onSaveExternal={saveExternalAndTest}
              onTestOnly={testOnly}
            />
            <DataDirPanel
              status={dataDirStatus}
              onPickDataDir={pickDataDir}
              onRestartBackend={restartBackend}
            />
          </div>,
        )}

        {renderPanel(
          'preferences',
          <BrowsePreferencesSettings
            preferences={browsePrefs}
            onUpdateDefaults={onUpdateGlobalDefaults}
            onResetAllOverrides={onResetAllSpaceOverrides}
            onClearAllMemories={onClearAllSpaceMemories}
          />,
        )}

        {renderPanel(
          'theme',
          <ColorThemeSettings
            settings={themeSettings}
            draft={themeDraft}
            busy={appearanceBusy}
            onDraftChange={onThemeDraftChange}
            onCommitSettings={onCommitThemeSettings}
          />,
        )}

        {renderPanel(
          'wallpaper',
          <WallpaperSettings
            settings={wallpaperSettings}
            busy={appearanceBusy}
            onPreviewSettings={onPreviewWallpaperSettings}
            onCommitSettings={onCommitWallpaperSettings}
          />,
        )}
      </div>
    </section>
  )
}

function CurrentConnectionPanel(props: { view: ConnectionView | undefined }): JSX.Element {
  const { view } = props
  return (
    <article className="cc-panel">
      <h2 className="cc-panel__title">当前连接</h2>
      {view === undefined ? (
        <Loading />
      ) : (
        <dl className="cc-panel__facts">
          <dt>连接模式</dt>
          <dd>
            <Badge tone={view.mode === 'builtin' ? 'ok' : 'neutral'}>
              {view.mode === 'builtin' ? '内置服务器' : '外部服务器'}
            </Badge>
          </dd>
          <dt>服务器地址</dt>
          <dd>{view.configured ? view.server : '未配置'}</dd>
          <dt>Key</dt>
          <dd>{view.configured ? view.keyMasked : '未配置'}</dd>
        </dl>
      )}
    </article>
  )
}

function ServerSourcePanel(props: {
  view: ConnectionView | undefined
  draftMode: ConnectionMode
  draftServer: string
  draftKey: string
  result: TestResult | undefined
  onDraftMode: (mode: ConnectionMode) => void
  onDraftServer: (value: string) => void
  onDraftKey: (value: string) => void
  onSwitchToBuiltin: () => Promise<void>
  onSaveExternal: () => Promise<void>
  onTestOnly: () => Promise<void>
}): JSX.Element {
  const {
    view,
    draftMode,
    draftServer,
    draftKey,
    result,
    onDraftMode,
    onDraftServer,
    onDraftKey,
    onSwitchToBuiltin,
    onSaveExternal,
    onTestOnly,
  } = props
  const builtinAvailable = view?.builtinAvailable ?? false
  const effectiveMode: ConnectionMode = builtinAvailable ? draftMode : 'external'
  const options = [
    ...(builtinAvailable ? [{ value: 'builtin', label: '内置服务器（推荐）' }] : []),
    { value: 'external', label: '外部服务器' },
  ]

  return (
    <article className="cc-panel">
      <h2 className="cc-panel__title">服务器来源</h2>
      <div className="cc-form">
        <Segmented
          ariaLabel="连接模式"
          options={options}
          value={effectiveMode}
          onChange={value => onDraftMode(value as ConnectionMode)}
        />
        {effectiveMode === 'builtin' ? (
          <BuiltinModeSection
            active={view?.mode === 'builtin'}
            onSwitchToBuiltin={onSwitchToBuiltin}
            onTestOnly={onTestOnly}
          />
        ) : (
          <ExternalModeForm
            draftServer={draftServer}
            draftKey={draftKey}
            hasSavedExternalKey={Boolean(view?.externalKeyMasked)}
            onDraftServer={onDraftServer}
            onDraftKey={onDraftKey}
            onSaveExternal={onSaveExternal}
            onTestOnly={onTestOnly}
          />
        )}
      </div>
      <TestResultSection result={result} />
    </article>
  )
}

function BuiltinModeSection(props: {
  active: boolean
  onSwitchToBuiltin: () => Promise<void>
  onTestOnly: () => Promise<void>
}): JSX.Element {
  const { active, onSwitchToBuiltin, onTestOnly } = props
  return (
    <>
      <p className="cc-muted">
        应用随包内置独立 eucli-rdd 与只读 Git 视图引擎，启动即按服务画像固定端口（默认 9371）自动托管并直连，本机 eucli-rd 命令行也可直接连接。
      </p>
      <div className="cc-form__actions">
        {!active ? (
          <AsyncButton variant="primary" onRun={onSwitchToBuiltin}>
            切换到内置服务器
          </AsyncButton>
        ) : null}
        <AsyncButton onRun={onTestOnly}>测试当前连接</AsyncButton>
      </div>
    </>
  )
}

function ExternalModeForm(props: {
  draftServer: string
  draftKey: string
  hasSavedExternalKey: boolean
  onDraftServer: (value: string) => void
  onDraftKey: (value: string) => void
  onSaveExternal: () => Promise<void>
  onTestOnly: () => Promise<void>
}): JSX.Element {
  const {
    draftServer,
    draftKey,
    hasSavedExternalKey,
    onDraftServer,
    onDraftKey,
    onSaveExternal,
    onTestOnly,
  } = props
  return (
    <form
      className="cc-form"
      onSubmit={event => {
        event.preventDefault()
      }}
    >
      <TextField
        id="cc-connection-server"
        label="外部服务器地址"
        placeholder="http://127.0.0.1:9371"
        help="独立部署的 eucli-rdd 服务监听地址（支持本机或远程服务）"
        value={draftServer}
        onChange={event => onDraftServer(event.target.value)}
      />
      <TextField
        id="cc-connection-key"
        label="Key"
        type="password"
        placeholder={hasSavedExternalKey ? '留空则沿用已保存的外部 Key' : '必填'}
        value={draftKey}
        onChange={event => onDraftKey(event.target.value)}
      />
      <div className="cc-form__actions">
        <AsyncButton variant="primary" onRun={onSaveExternal}>
          保存并测试
        </AsyncButton>
        <AsyncButton onRun={onTestOnly}>只测试当前连接</AsyncButton>
      </div>
    </form>
  )
}

function TestResultSection(props: { result: TestResult | undefined }): JSX.Element {
  const { result } = props
  return (
    <div className="cc-panel__result">
      <h3 className="cc-panel__subtitle">测试结果</h3>
      {result === undefined ? (
        <p className="cc-muted">尚未测试</p>
      ) : result.kind === 'ok' ? (
        <dl className="cc-panel__facts">
          <dt>状态</dt>
          <dd>连接正常（{formatTime(result.at)}）</dd>
          <dt>服务器版本</dt>
          <dd>{result.ping.version}</dd>
          <dt>接口版本</dt>
          <dd>{result.ping.apiVersion}</dd>
        </dl>
      ) : (
        <ErrorBanner error={result.error} />
      )}
    </div>
  )
}

function DataDirPanel(props: {
  status: DataDirStatus | undefined
  onPickDataDir: () => Promise<void>
  onRestartBackend: () => Promise<void>
}): JSX.Element {
  const { status, onPickDataDir, onRestartBackend } = props
  const writableLabel = status ? (status.writable ? '是' : '否') : '—'
  return (
    <article className="cc-panel">
      <h2 className="cc-panel__title">本机后台与数据目录</h2>
      <dl className="cc-panel__facts">
        <dt>当前数据目录</dt>
        <dd>{status?.dataDir ?? '—'}</dd>
        <dt>默认数据目录</dt>
        <dd>{status?.defaultDataDir ?? '—'}</dd>
        <dt>可写</dt>
        <dd>{writableLabel}</dd>
        {status?.error ? (
          <>
            <dt>错误</dt>
            <dd>{status.error}</dd>
          </>
        ) : null}
      </dl>
      <div className="cc-form__actions">
        <AsyncButton onRun={onPickDataDir}>选择数据目录</AsyncButton>
        <AsyncButton onRun={onRestartBackend}>重启后台</AsyncButton>
      </div>
      <p className="cc-muted">连接配置保存在数据目录的 connection.toml 中，内置服务器数据存放在 server/ 子目录。</p>
    </article>
  )
}
