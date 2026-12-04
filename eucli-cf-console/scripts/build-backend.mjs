import fs from 'node:fs/promises'
import path from 'node:path'
import process from 'node:process'
import { execFile } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(__dirname, '..')
const factoryDir = path.resolve(appDir, '..', 'eucli-code-factory')
const tauriDir = path.join(appDir, 'src-tauri')
const binariesDir = path.join(tauriDir, 'binaries')
const debugDir = path.join(tauriDir, 'target', 'debug')

function run(command, args, options = {}) {
  return new Promise((resolve, reject) => {
    execFile(command, args, { cwd: appDir, ...options }, (error, stdout, stderr) => {
      if (stdout) process.stdout.write(stdout)
      if (stderr) process.stderr.write(stderr)
      if (error) reject(error)
      else resolve()
    })
  })
}

async function hostTuple() {
  const chunks = []
  await new Promise((resolve, reject) => {
    execFile('rustc', ['--print', 'host-tuple'], (error, stdout, stderr) => {
      if (stderr) process.stderr.write(stderr)
      if (error) reject(error)
      else {
        chunks.push(stdout)
        resolve()
      }
    })
  })
  const tuple = chunks.join('').trim()
  if (!tuple) throw new Error('Failed to resolve Rust host tuple')
  return tuple
}

function sidecarName(tuple) {
  return process.platform === 'win32'
    ? `eucli-code-factory-console-backend-${tuple}.exe`
    : `eucli-code-factory-console-backend-${tuple}`
}

function devSidecarName() {
  return process.platform === 'win32'
    ? 'eucli-code-factory-console-backend.exe'
    : 'eucli-code-factory-console-backend'
}

async function ensureFactoryDir() {
  try {
    const info = await fs.stat(factoryDir)
    if (!info.isDirectory()) throw new Error('not a directory')
  } catch {
    throw new Error(`找不到工厂模块目录：${factoryDir}`)
  }
}

async function main() {
  await ensureFactoryDir()
  const tuple = await hostTuple()
  const output = path.join(binariesDir, sidecarName(tuple))
  const devOutput = path.join(debugDir, devSidecarName())
  await fs.mkdir(binariesDir, { recursive: true })
  await fs.mkdir(debugDir, { recursive: true })
  await run('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', output, './cmd/eucli-cf-console'], {
    cwd: factoryDir,
    env: { ...process.env, GOTOOLCHAIN: 'local' },
  })
  await fs.copyFile(output, devOutput)
  // release 装配要求这份文件已经在 release 目录里：
  // Tauri 只把它放在 binaries，不会搬过去，正式构建时这里补齐。
  const releaseDir = path.join(tauriDir, 'target', 'release')
  await fs.mkdir(releaseDir, { recursive: true })
  await fs.copyFile(output, path.join(releaseDir, devSidecarName()))
}

main().catch(error => {
  process.stderr.write(`[eucli-code-factory-console-backend] ${String(error?.message || error)}\n`)
  process.exit(1)
})
