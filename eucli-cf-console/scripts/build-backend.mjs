import { createHash } from 'node:crypto'
import fs from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { execFile } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(__dirname, '..')
const repoRoot = path.resolve(appDir, '..')
const factoryDir = path.join(repoRoot, 'eucli-code-factory')
const gitviewDir = path.join(repoRoot, 'eucli-cfd-gitview')
const tauriDir = path.join(appDir, 'src-tauri')
const binariesDir = path.join(tauriDir, 'binaries')
const debugDir = path.join(tauriDir, 'target', 'debug')
const EXE = process.platform === 'win32' ? '.exe' : ''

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

async function readAppVersion() {
  const raw = await fs.readFile(path.join(appDir, 'package.json'), 'utf8')
  const pkg = JSON.parse(raw)
  const version = String(pkg?.version || '').trim()
  if (!version) throw new Error('eucli-cf-console/package.json 缺少 version')
  return version
}

function tupleBinaryPath(name, tuple) {
  return path.join(binariesDir, `${name}-${tuple}${EXE}`)
}

function devBinaryPath(name) {
  return path.join(debugDir, `${name}${EXE}`)
}

async function ensureDirExists(dir, label) {
  try {
    const info = await fs.stat(dir)
    if (!info.isDirectory()) throw new Error('not a directory')
  } catch {
    throw new Error(`找不到${label}目录：${dir}`)
  }
}

function gitviewTargetDir() {
  if (process.env.EUCLI_GITVIEW_CARGO_TARGET_DIR) {
    return process.env.EUCLI_GITVIEW_CARGO_TARGET_DIR
  }
  // 独立于 src-tauri 的短路径 Cargo 缓存目录，避免深工作树下 Windows 链接路径超限。
  const hash = createHash('sha256').update(gitviewDir).digest('hex').slice(0, 12)
  return path.join(os.tmpdir(), `eucli-cf-gitview-${hash}`)
}

async function main() {
  await ensureDirExists(factoryDir, '工厂 Go 模块')
  await ensureDirExists(gitviewDir, 'Git 视图 Rust 工程')
  const [tuple, version] = await Promise.all([hostTuple(), readAppVersion()])
  await fs.mkdir(binariesDir, { recursive: true })
  await fs.mkdir(debugDir, { recursive: true })

  const goEnv = { ...process.env, GOTOOLCHAIN: 'local' }

  // 1. 控制台后台小进程（负责本机 WebSocket、连接配置与内置服务端托管）
  const backendOut = tupleBinaryPath('eucli-code-factory-console-backend', tuple)
  await run('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', backendOut, './cmd/eucli-cf-console'], {
    cwd: factoryDir,
    env: goEnv,
  })
  await fs.copyFile(backendOut, devBinaryPath('eucli-code-factory-console-backend'))

  // 2. 内置独立 HTTP 服务器 eucli-cfd（注入与桌面包一致的版本号）
  const serverOut = tupleBinaryPath('eucli-cfd', tuple)
  await run(
    'go',
    ['build', '-trimpath', '-ldflags', `-s -w -X main.version=${version}`, '-o', serverOut, './cmd/eucli-cfd'],
    { cwd: factoryDir, env: goEnv },
  )
  await fs.copyFile(serverOut, devBinaryPath('eucli-cfd'))

  // 3. 只读 Git 视图子进程 eucli-cfd-gitview（与 eucli-cfd 同目录随桌面包一起分发）
  const targetDir = gitviewTargetDir()
  await run(
    'cargo',
    ['build', '--release', '--locked', '--manifest-path', path.join(gitviewDir, 'Cargo.toml'), '--target-dir', targetDir],
    { cwd: repoRoot, env: { ...process.env, CARGO_TARGET_DIR: targetDir } },
  )
  const builtGitview = path.join(targetDir, 'release', `eucli-cfd-gitview${EXE}`)
  const gitviewOut = tupleBinaryPath('eucli-cfd-gitview', tuple)
  await fs.copyFile(builtGitview, gitviewOut)
  await fs.copyFile(gitviewOut, devBinaryPath('eucli-cfd-gitview'))
}

main().catch(error => {
  process.stderr.write(`[eucli-code-factory-console-backend] ${String(error?.message || error)}\n`)
  process.exit(1)
})
