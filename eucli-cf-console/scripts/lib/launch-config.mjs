// 启动配置（launch/launch.local.json）的读取：开发期脚本、vite 配置与 tauri 配置共用。
//
// 这份文件由 eucli-cfd 开分支时从 launch/launch.example.json 渲染而来，不进 git；
// 本地没有它时一切按仓库默认行为，所以调用方都可以直接把它当作可选项。
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const appDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')

export const LAUNCH_CONFIG_FILE = 'launch.local.json'
export const launchConfigPath = path.join(appDir, 'launch', LAUNCH_CONFIG_FILE)
export const DEFAULT_DEV_SERVER_PORT = 1443

/** 读启动配置；文件不存在时返回 null。内容不合法时直接报错，不静默兜底。 */
export function readLaunchConfig() {
  if (!fs.existsSync(launchConfigPath)) return null
  const text = fs.readFileSync(launchConfigPath, 'utf8')
  try {
    return JSON.parse(text)
  } catch (error) {
    throw new Error(`启动配置 ${launchConfigPath} 不是合法 JSON：${error.message}`)
  }
}

/** 前端开发服务器端口：启动配置里没有就用默认值。 */
export function devServerPort() {
  const config = readLaunchConfig()
  const port = config?.devServerPort
  if (port === undefined) return DEFAULT_DEV_SERVER_PORT
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error(`启动配置 ${launchConfigPath} 的 devServerPort 不合法：${port}`)
  }
  return port
}

/** 开发程序本体所在目录，启动配置要复制到这里。 */
export function devBinaryDir() {
  return path.join(appDir, 'src-tauri', 'target', 'debug')
}
