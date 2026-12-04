import fs from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { LAUNCH_CONFIG_FILE, devBinaryDir, launchConfigPath } from './lib/launch-config.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(__dirname, '..')

async function copyAssets(target) {
  await fs.rm(path.join(target, 'assets'), { recursive: true, force: true })
  await fs.mkdir(target, { recursive: true })
  await fs.cp(path.join(appDir, 'assets'), path.join(target, 'assets'), { recursive: true })
}

// 启动配置只进开发产物：有本地启动配置就复制到开发程序本体旁边，没有就清掉旧副本。
// 不清理会让上一次的实例名与端口留在原地，启动时读到的就是别的分支的值。
async function syncLaunchConfig(target) {
  const dest = path.join(target, LAUNCH_CONFIG_FILE)
  try {
    await fs.copyFile(launchConfigPath, dest)
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    await fs.rm(dest, { force: true })
  }
}

await copyAssets(path.join(appDir, 'src-tauri', 'target', 'debug'))
await copyAssets(path.join(appDir, 'src-tauri', 'target', 'resources'))
await syncLaunchConfig(devBinaryDir())
