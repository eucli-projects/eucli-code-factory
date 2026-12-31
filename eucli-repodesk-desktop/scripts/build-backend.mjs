import { createHash } from 'node:crypto'
import fs from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { execFile } from 'node:child_process'
import { fileURLToPath, pathToFileURL } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(__dirname, '..')
const repoRoot = path.resolve(appDir, '..')
const factoryDir = path.join(repoRoot, 'eucli-repodesk')
const gitviewDir = path.join(repoRoot, 'eucli-rdd-gitview')
const tauriDir = path.join(appDir, 'src-tauri')
const binariesDir = path.join(tauriDir, 'binaries')
const debugDir = path.join(tauriDir, 'target', 'debug')
const EXE = process.platform === 'win32' ? '.exe' : ''
const WINDOWS_SAFE_TARGET_PATH_LIMIT = 100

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
  if (!version) throw new Error('eucli-repodesk-desktop/package.json 缺少 version')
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

/**
 * 解析 eucli-rdd-gitview 的 Cargo 编译目标目录：
 * - 显式 EUCLI_GITVIEW_CARGO_TARGET_DIR 优先；
 * - 短路径（如云端 CI 与常规本地仓库）直接落位 crate 原生 target，确保命中 rust-cache；
 * - 仅 Windows 超长深工作树路径（> 100 字符）分流到按路径取哈希的短临时目录以防 LNK1104。
 */
export function resolveGitviewTargetDir(
  crateDir = gitviewDir,
  { env = process.env, platform = process.platform, tmpDir = os.tmpdir() } = {},
) {
  const explicit = String(env.EUCLI_GITVIEW_CARGO_TARGET_DIR || '').trim()
  if (explicit) return explicit
  const nativeTarget = path.join(crateDir, 'target')
  if (platform !== 'win32' || nativeTarget.length <= WINDOWS_SAFE_TARGET_PATH_LIMIT) {
    return nativeTarget
  }
  const hash = createHash('sha256').update(crateDir).digest('hex').slice(0, 12)
  return path.join(tmpDir, `eucli-rd-gitview-${hash}`)
}

async function buildConsoleBackend(tuple, goEnv) {
  const backendOut = tupleBinaryPath('eucli-repodesk-backend', tuple)
  await run('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', backendOut, './cmd/eucli-repodesk-backend'], {
    cwd: factoryDir,
    env: goEnv,
  })
  await fs.copyFile(backendOut, devBinaryPath('eucli-repodesk-backend'))
}

async function buildEmbeddedServer(tuple, version, goEnv) {
  const serverOut = tupleBinaryPath('eucli-rdd', tuple)
  await run(
    'go',
    ['build', '-trimpath', '-ldflags', `-s -w -X main.version=${version}`, '-o', serverOut, './cmd/eucli-rdd'],
    { cwd: factoryDir, env: goEnv },
  )
  await fs.copyFile(serverOut, devBinaryPath('eucli-rdd'))
}

async function buildGitView(tuple) {
  const targetDir = resolveGitviewTargetDir(gitviewDir)
  await run(
    'cargo',
    ['build', '--release', '--locked', '--manifest-path', path.join(gitviewDir, 'Cargo.toml'), '--target-dir', targetDir],
    { cwd: repoRoot, env: { ...process.env, CARGO_TARGET_DIR: targetDir } },
  )
  const builtGitview = path.join(targetDir, 'release', `eucli-rdd-gitview${EXE}`)
  const gitviewOut = tupleBinaryPath('eucli-rdd-gitview', tuple)
  await fs.copyFile(builtGitview, gitviewOut)
  await fs.copyFile(gitviewOut, devBinaryPath('eucli-rdd-gitview'))
}

async function main() {
  await ensureDirExists(factoryDir, 'RepoDesk Go 模块')
  await ensureDirExists(gitviewDir, 'Git 视图 Rust 工程')
  const [tuple, version] = await Promise.all([hostTuple(), readAppVersion()])
  await fs.mkdir(binariesDir, { recursive: true })
  await fs.mkdir(debugDir, { recursive: true })

  const goEnv = { ...process.env, GOTOOLCHAIN: 'local' }
  // 三个独立二进制产物输出路径互不重叠，并行编译缩短桌面发版总耗时。
  await Promise.all([
    buildConsoleBackend(tuple, goEnv),
    buildEmbeddedServer(tuple, version, goEnv),
    buildGitView(tuple),
  ])
}

const isDirectRun =
  process.argv[1] !== undefined &&
  pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url

if (isDirectRun) {
  main().catch(error => {
    process.stderr.write(`[eucli-repodesk-backend] ${String(error?.message || error)}\n`)
    process.exit(1)
  })
}
