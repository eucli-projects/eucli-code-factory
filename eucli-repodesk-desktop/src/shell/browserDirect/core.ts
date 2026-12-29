// @tauri-apps/api/core 的受控浏览器直连替身。
// 只实现控制台界面实际使用的壳命令；未知命令立即失败，避免静默兜底。
import { loadBrowserDirectEndpoint } from './endpoint.ts'

type DataDirStatus = {
  dataDir: string
  defaultDataDir: string
  configuredDataDir: string | null
  writable: boolean
  error: string | null
}

async function dataDirStatus(): Promise<DataDirStatus> {
  const endpoint = await loadBrowserDirectEndpoint()
  return {
    dataDir: endpoint.dataDir,
    defaultDataDir: endpoint.dataDir,
    configuredDataDir: null,
    writable: true,
    error: null,
  }
}

/** 执行壳命令。参数形状与 Tauri invoke 一致。 */
export async function invoke<T>(command: string, args?: Record<string, unknown>): Promise<T> {
  switch (command) {
    case 'backend_endpoint': {
      const endpoint = await loadBrowserDirectEndpoint()
      return {
        mode: 'direct',
        transport: 'local-websocket',
        url: endpoint.url,
        token: endpoint.token,
        protocolVersion: 1,
      } as T
    }
    case 'app_ready':
      return undefined as T
    case 'fw_launch_info':
      return { launched: false, standalone: true, mode: 'standalone' } as T
    case 'fw_initial_command':
      return null as T
    case 'data_dir_status':
    case 'restart_backend':
      return (await dataDirStatus()) as T
    case 'pick_data_dir':
    case 'pick_folder':
      return null as T
    case 'hide_to_tray':
      return undefined as T
    case 'open_external_url': {
      const url = String(args?.url ?? '').trim()
      if (url) window.open(url, '_blank', 'noopener,noreferrer')
      return undefined as T
    }
    default:
      throw new Error(`浏览器直连适配层不支持壳命令：${command}`)
  }
}
