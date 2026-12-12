import { invoke } from '@tauri-apps/api/core'
import { listen } from '@tauri-apps/api/event'
import { getCurrentWindow } from '@tauri-apps/api/window'

export type FwLaunchInfo = { launched: boolean; standalone: boolean; mode: string }

export type DataDirStatus = {
  dataDir: string
  defaultDataDir: string
  configuredDataDir?: string | null
  writable: boolean
  error?: string | null
}

/** 壳暴露的全部命令只在这里调用。 */
export const shell = {
  appReady: () => invoke<void>('app_ready'),
  launchInfo: () => invoke<FwLaunchInfo>('fw_launch_info'),
  initialCommand: () => invoke<string | null>('fw_initial_command'),
  dataDirStatus: () => invoke<DataDirStatus>('data_dir_status'),
  pickDataDir: () => invoke<DataDirStatus | null>('pick_data_dir'),
  restartBackend: () => invoke<DataDirStatus>('restart_backend'),
  hideToTray: () => invoke<void>('hide_to_tray'),
  pickFolder: (title: string) => invoke<string | null>('pick_folder', { title }),
  startDragging: () => getCurrentWindow().startDragging(),
  minimizeWindow: () => getCurrentWindow().minimize(),
  toggleMaximizeWindow: () => getCurrentWindow().toggleMaximize(),
  onCommand: (handler: (command: string) => void) =>
    listen<{ command?: string }>('fw-app-command', e => {
      const c = String(e.payload?.command || '').trim()
      if (c) handler(c)
    }),
}

/** 取启动信息；失败时按独立运行处理，这是模范应用原有的行为。 */
export async function loadLaunchInfo(): Promise<FwLaunchInfo> {
  try {
    return await shell.launchInfo()
  } catch {
    return { launched: false, standalone: true, mode: 'standalone' }
  }
}
