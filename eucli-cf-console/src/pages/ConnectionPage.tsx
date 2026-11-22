import * as React from 'react'
import { useBackend, useCall } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { toBackendError } from '../backend/errors.ts'
import { formatTime } from '../format.ts'
import type { DataDirStatus } from '../shell/shell.ts'
import { shell } from '../shell/shell.ts'
import { AsyncButton } from '../ui/AsyncButton.tsx'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'
import { TextField } from '../ui/Field.tsx'
import { useToast } from '../ui/Toast.tsx'
import type { Ping } from '../api/types.ts'

export type ConnectionPageProps = {
  onSaved: () => void
  dataDirStatus: DataDirStatus | undefined
  onDataDirChanged: () => void
}

type TestResult =
  | { kind: 'ok'; ping: Ping; at: string }
  | { kind: 'failed'; error: BackendError }

/** ConnectionPage 是连接设置页：当前连接、修改连接、本机后台。 */
export function ConnectionPage(props: ConnectionPageProps): JSX.Element {
  const { onSaved, dataDirStatus, onDataDirChanged } = props
  const call = useCall()
  const toast = useToast()
  const backend = useBackend()
  const backendRestart = backend.restart

  const [configured, setConfigured] = React.useState<boolean | undefined>(undefined)
  const [server, setServer] = React.useState('')
  const [keyMasked, setKeyMasked] = React.useState('')
  const [draftServer, setDraftServer] = React.useState('')
  const [draftKey, setDraftKey] = React.useState('')
  const [result, setResult] = React.useState<TestResult | undefined>(undefined)

  const load = React.useCallback(async () => {
    const view = await call('connection.get', {})
    setConfigured(view.configured)
    setServer(view.server)
    setKeyMasked(view.keyMasked)
    setDraftServer(view.server)
  }, [call])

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

  const saveAndTest = React.useCallback(async () => {
    setResult(undefined)
    try {
      const view = await call('connection.save', { server: draftServer, key: draftKey })
      setConfigured(view.configured)
      setServer(view.server)
      setKeyMasked(view.keyMasked)
      setDraftKey('')
      onSaved()
      await ping()
    } catch (error) {
      setResult({ kind: 'failed', error: toBackendError(error) })
      throw error
    }
  }, [call, draftKey, draftServer, onSaved, ping])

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

  return (
    <section className="cc-page">
      <h1 className="cc-page__title">连接设置</h1>

      <article className="cc-panel">
        <h2 className="cc-panel__title">当前连接</h2>
        {configured === undefined ? (
          <Loading />
        ) : (
          <dl className="cc-panel__facts">
            <dt>服务器地址</dt>
            <dd>{configured ? server : '未配置'}</dd>
            <dt>Key</dt>
            <dd>{configured ? keyMasked : '未配置'}</dd>
          </dl>
        )}
      </article>

      <article className="cc-panel">
        <h2 className="cc-panel__title">修改连接</h2>
        <form
          className="cc-form"
          onSubmit={event => {
            event.preventDefault()
          }}
        >
          <TextField
            id="cc-connection-server"
            label="服务器地址"
            placeholder="http://127.0.0.1:9371"
            help="eucli-cfd 的监听地址，可在 fast-window 中 eucli-cfd 的连接信息里查看"
            value={draftServer}
            onChange={event => setDraftServer(event.target.value)}
          />
          <TextField
            id="cc-connection-key"
            label="Key"
            type="password"
            placeholder={configured ? '留空则沿用已保存的 Key' : '必填'}
            value={draftKey}
            onChange={event => setDraftKey(event.target.value)}
          />
          <div className="cc-form__actions">
            <AsyncButton variant="primary" onRun={saveAndTest}>
              保存并测试
            </AsyncButton>
            <AsyncButton onRun={testOnly}>只测试当前连接</AsyncButton>
          </div>
        </form>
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
              <dt>git</dt>
              <dd>{result.ping.git}</dd>
            </dl>
          ) : (
            <ErrorBanner error={result.error} />
          )}
        </div>
      </article>

      <article className="cc-panel">
        <h2 className="cc-panel__title">本机后台</h2>
        <dl className="cc-panel__facts">
          <dt>当前数据目录</dt>
          <dd>{dataDirStatus?.dataDir ?? '—'}</dd>
          <dt>默认数据目录</dt>
          <dd>{dataDirStatus?.defaultDataDir ?? '—'}</dd>
          <dt>可写</dt>
          <dd>{dataDirStatus ? (dataDirStatus.writable ? '是' : '否') : '—'}</dd>
          {dataDirStatus?.error ? (
            <>
              <dt>错误</dt>
              <dd>{dataDirStatus.error}</dd>
            </>
          ) : null}
        </dl>
        <div className="cc-form__actions">
          <AsyncButton onRun={pickDataDir}>选择数据目录</AsyncButton>
          <AsyncButton onRun={restartBackend}>重启后台</AsyncButton>
        </div>
        <p className="cc-muted">连接配置保存在数据目录的 connection.toml 中</p>
      </article>
    </section>
  )
}
