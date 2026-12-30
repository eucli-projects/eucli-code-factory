import * as React from 'react'
import type { Call } from '../api/methods.ts'
import { useBackend } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { POLL, usePolling } from '../hooks/usePolling.ts'
import { ConnectionPage } from '../pages/ConnectionPage.tsx'
import { OverviewPage } from '../pages/OverviewPage.tsx'
import { SpacePage } from '../pages/SpacePage.tsx'
import type { DataDirStatus, FwLaunchInfo } from '../shell/shell.ts'
import { loadLaunchInfo, shell } from '../shell/shell.ts'
import { AsyncButton } from '../ui/AsyncButton.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import type { Route, SpaceTab } from './route.ts'
import { routeForCommand } from './route.ts'
import { Topbar } from './Topbar.tsx'

/** App 是界面的外框：路由、导航与顶栏。 */
export function App(): JSX.Element {
  const backend = useBackend()

  if (backend.phase === 'starting') {
    return (
      <div className="cc-fullscreen">
        <Loading text="正在启动控制台后台" />
      </div>
    )
  }

  if (backend.phase === 'failed') {
    return <BackendFailure error={backend.error} restart={backend.restart} />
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

  const navigate = React.useCallback((next: Route) => setRoute(next), [])
  const navigateRef = React.useRef(navigate)
  navigateRef.current = navigate
  const routeRef = React.useRef(route)
  routeRef.current = route

  // 挂载：通知壳界面已就绪（一次），取启动信息与初始命令，订阅运行中命令。
  const readyRef = React.useRef(false)
  React.useEffect(() => {
    if (readyRef.current) return
    readyRef.current = true
    void shell.appReady().catch(() => {})
  }, [])

  React.useEffect(() => {
    let cancelled = false
    void (async () => {
      const [info, command] = await Promise.all([
        loadLaunchInfo(),
        shell.initialCommand().catch(() => null),
      ])
      if (cancelled) return
      setLaunchInfo(info)
      const initial = command ? routeForCommand(command) : undefined
      if (initial) navigateRef.current(initial)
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

  return (
    <div className="cc-shell">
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
        onOpenConnection={() => navigate({ page: 'connection' })}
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
          })}
        </main>
      </div>
    </div>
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
          spaceId={route.spaceId}
          tab={route.tab}
          initialTarget={route.target}
          onTabChange={(tab, target) => ctx.navigate({ page: 'space', spaceId: route.spaceId, tab, target })}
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
      return '连接设置'
  }
}
