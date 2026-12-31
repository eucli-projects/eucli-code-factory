// 按需构建并定位实机验证所需的真实产物。
//
// 构建输出全部落在系统临时目录（按仓库根取短哈希），既不写死本机路径，
// 也能在深工作树下把 Cargo 的目标目录换成短路径，规避 Windows 的 LNK1104。
// 源码比产物新时自动重建；--skip-build 时只校验产物存在。
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { spawnSync } from 'node:child_process'

const WINDOWS = process.platform === 'win32'
const EXE = WINDOWS ? '.exe' : ''
const WINDOWS_SAFE_TARGET_PATH_LIMIT = 100

/** 由仓库根路径取短哈希，隔离同一台机器上的多个工作树。 */
function shortHash(repoRoot) {
  return createHash('sha256').update(repoRoot).digest('hex').slice(0, 12)
}

/**
 * 解析 Rust crate 的 Cargo 目标目录：
 * - 显式环境变量（指定 envVar 或 CARGO_TARGET_DIR）优先；
 * - 短路径（如云端 CI 与常规本地目录）直接复用 crate 原生 target 以命中 rust-cache；
 * - 仅 Windows 超长深工作树路径（> 100 字符）分流到按目录取哈希的短临时目录以防 LNK1104。
 */
export function resolveCargoTargetDir(
  crateDir,
  { prefix = 'eucli-rd-cargo', envVar = '', env = process.env, platform = process.platform, tmpDir = os.tmpdir() } = {},
) {
  const fromSpecific = envVar ? String(env[envVar] || '').trim() : ''
  if (fromSpecific) return fromSpecific
  const fromGlobal = String(env.CARGO_TARGET_DIR || '').trim()
  if (fromGlobal) return fromGlobal
  const nativeTarget = path.join(crateDir, 'target')
  if (platform !== 'win32' || nativeTarget.length <= WINDOWS_SAFE_TARGET_PATH_LIMIT) {
    return nativeTarget
  }
  return path.join(tmpDir, `${prefix}-${shortHash(crateDir)}`)
}

/** 全部 Go/Rust/控制台后台产物的稳定存放目录。 */
export function binaryDir(repoRoot) {
  return path.join(os.tmpdir(), `eucli-rd-verify-bin-${shortHash(repoRoot)}`)
}

/** 实机验证需要的四个 Go 可执行文件与一个 Rust 子进程。 */
export function binaryPaths(repoRoot) {
  const dir = binaryDir(repoRoot)
  return {
    dir,
    eucliRdd: path.join(dir, `eucli-rdd${EXE}`),
    eucliRd: path.join(dir, `eucli-rd${EXE}`),
    consoleBackend: path.join(dir, `eucli-repodesk-backend${EXE}`),
    testdata: path.join(dir, `eucli-rd-testdata${EXE}`),
    gitview: path.join(dir, `eucli-rdd-gitview${EXE}`),
  }
}

function latestMtime(inputs) {
  let latest = 0
  for (const input of inputs) {
    if (!fs.existsSync(input)) continue
    const stat = fs.statSync(input)
    if (stat.isDirectory()) latest = Math.max(latest, latestMtime(listTree(input)))
    else latest = Math.max(latest, stat.mtimeMs)
  }
  return latest
}

function listTree(dir) {
  const out = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) out.push(...listTree(full))
    else if (entry.isFile()) out.push(full)
  }
  return out
}

function isFresh(binaryPath, sources) {
  if (!fs.existsSync(binaryPath)) return false
  return fs.statSync(binaryPath).mtimeMs >= latestMtime(sources)
}

function requireFile(filePath, what) {
  if (!fs.existsSync(filePath)) {
    throw new Error(`${what} 不存在：${filePath}；请先去掉 --skip-build 完成构建`)
  }
  return filePath
}

function cmdQuote(value) {
  const raw = String(value)
  if (!raw) return '""'
  if (!/[\s"^&|<>%]/.test(raw)) return raw
  return `"${raw.replaceAll('%', '%%').replace(/["^]/g, match => `^${match}`)}"`
}

/** pnpm 在 Windows 上是 .cmd 垫片，经 cmd.exe 调用并逐参数转义，避免 shell:true 的注入告警。 */
function resolveBuildCommand(command, args) {
  if (WINDOWS && command === 'pnpm') {
    return {
      command: process.env.ComSpec || 'cmd.exe',
      args: ['/d', '/s', '/c', ['pnpm.cmd', ...args].map(cmdQuote).join(' ')],
    }
  }
  return { command, args }
}

function runBuild(command, args, { cwd, env, label }) {
  const spec = resolveBuildCommand(command, args)
  // 构建进度属于诊断信息，统一走 stderr：stdout 留给 --json 的数据输出。
  process.stderr.write(`[binaries] 构建 ${label}：${command} ${args.join(' ')}\n`)
  const result = spawnSync(spec.command, spec.args, {
    cwd,
    env,
    stdio: 'inherit',
    windowsHide: true,
  })
  if (result.error) throw new Error(`${label} 无法启动：${result.error.message}`)
  if ((result.status ?? -1) !== 0) throw new Error(`${label} 失败：退出码 ${result.status}`)
}

// ---------------------------------------------------------------------------
// Go 可执行文件
// ---------------------------------------------------------------------------

function goSources(repoRoot) {
  const factory = path.join(repoRoot, 'eucli-repodesk')
  return [
    path.join(factory, 'go.mod'),
    path.join(factory, 'go.sum'),
    path.join(factory, 'cmd'),
    path.join(factory, 'internal'),
  ]
}

function ensureGoBinaries(repoRoot, { skipBuild }) {
  const paths = binaryPaths(repoRoot)
  const sources = goSources(repoRoot)
  if (!skipBuild && !isFresh(paths.eucliRdd, sources)) {
    fs.mkdirSync(paths.dir, { recursive: true })
    runBuild(
      'go',
      [
        'build',
        '-trimpath',
        '-o',
        paths.dir,
        './cmd/eucli-rdd',
        './cmd/eucli-rd',
        './cmd/eucli-repodesk-backend',
        './cmd/eucli-rd-testdata',
      ],
      {
        cwd: path.join(repoRoot, 'eucli-repodesk'),
        env: { ...process.env, GOTOOLCHAIN: 'local' },
        label: 'eucli-rdd / eucli-rd / 控制台后台 / 测试数据生成器',
      },
    )
  }
  for (const [name, file] of Object.entries({
    eucliRdd: paths.eucliRdd,
    eucliRd: paths.eucliRd,
    consoleBackend: paths.consoleBackend,
    testdata: paths.testdata,
  })) {
    requireFile(file, `Go 产物 ${name}`)
  }
  return paths
}

// ---------------------------------------------------------------------------
// Rust Git 视图子进程
// ---------------------------------------------------------------------------

function rustSources(repoRoot) {
  const crate = path.join(repoRoot, 'eucli-rdd-gitview')
  return [
    path.join(crate, 'Cargo.toml'),
    path.join(crate, 'Cargo.lock'),
    path.join(crate, 'src'),
  ]
}

function ensureGitview(repoRoot, { skipBuild }) {
  const paths = binaryPaths(repoRoot)
  const sources = rustSources(repoRoot)
  if (!skipBuild && !isFresh(paths.gitview, sources)) {
    const gitviewDir = path.join(repoRoot, 'eucli-rdd-gitview')
    const targetDir = resolveCargoTargetDir(gitviewDir, {
      prefix: 'eucli-rd-gitview',
      envVar: 'EUCLI_GITVIEW_CARGO_TARGET_DIR',
    })
    fs.mkdirSync(paths.dir, { recursive: true })
    runBuild(
      'cargo',
      [
        'build',
        '--release',
        '--locked',
        '--manifest-path',
        path.join(gitviewDir, 'Cargo.toml'),
        '--target-dir',
        targetDir,
      ],
      {
        cwd: repoRoot,
        env: { ...process.env, CARGO_TARGET_DIR: targetDir },
        label: 'eucli-rdd-gitview',
      },
    )
    const built = path.join(targetDir, 'release', `eucli-rdd-gitview${EXE}`)
    requireFile(built, 'eucli-rdd-gitview 构建产物')
    fs.copyFileSync(built, paths.gitview)
  }
  requireFile(paths.gitview, 'Rust 产物 eucli-rdd-gitview')
  return paths
}

/** 确保全部 Go 与 Rust 产物就绪，返回路径表。 */
export function ensureBinaries(repoRoot, { skipBuild = false } = {}) {
  const go = ensureGoBinaries(repoRoot, { skipBuild })
  const rust = ensureGitview(repoRoot, { skipBuild })
  return { ...go, ...rust }
}

// ---------------------------------------------------------------------------
// 控制台桌面装配包
// ---------------------------------------------------------------------------

const TAURI_SCHEMA_DIR = path.join('src-tauri', 'gen', 'schemas')

/** 默认的 dev 装配包目录（v5-windows-dev/package）。 */
export function defaultConsoleAppDir(repoRoot) {
  return path.join(repoRoot, 'eucli-repodesk-desktop', 'dist-app', 'v5-windows-dev', 'package')
}

function consoleAppSources(repoRoot) {
  return [
    path.join(repoRoot, 'eucli-repodesk-desktop', 'src'),
    path.join(repoRoot, 'eucli-repodesk-desktop', 'src-tauri', 'src'),
    path.join(repoRoot, 'eucli-repodesk', 'cmd', 'eucli-repodesk-desktop'),
    path.join(repoRoot, 'eucli-repodesk', 'cmd', 'eucli-rdd'),
    path.join(repoRoot, 'eucli-repodesk', 'internal'),
    path.join(repoRoot, 'eucli-rdd-gitview', 'src'),
  ]
}

/** 判定装配包是否缺失或陈旧。 */
export function consoleAppStale(repoRoot, appDir = defaultConsoleAppDir(repoRoot)) {
  const executable = path.join(appDir, `eucli-repodesk${EXE}`)
  if (!fs.existsSync(executable)) return { stale: true, reason: '缺少装配包可执行文件' }
  if (fs.statSync(executable).mtimeMs < latestMtime(consoleAppSources(repoRoot))) {
    return { stale: true, reason: '源码比装配包新' }
  }
  return { stale: false, reason: '装配包是新的' }
}

/** 快照 tauri-build 可能改写的已跟踪 schema 文件。 */
export function snapshotTauriSchemas(repoRoot) {
  const dir = path.join(repoRoot, 'eucli-repodesk-desktop', TAURI_SCHEMA_DIR)
  if (!fs.existsSync(dir)) return []
  return fs
    .readdirSync(dir)
    .filter(name => name.endsWith('.json'))
    .map(name => {
      const file = path.join(dir, name)
      return { file, content: fs.readFileSync(file) }
    })
}

/** 把 schema 文件恢复到快照内容；内容相同则不触碰 mtime。 */
export function restoreTauriSchemas(snapshot) {
  const changed = []
  for (const { file, content } of snapshot) {
    if (!fs.existsSync(file) || !fs.readFileSync(file).equals(content)) {
      fs.writeFileSync(file, content)
      changed.push(file)
    }
  }
  return changed
}

/**
 * 把既有目标目录的内容迁到短路径。跨盘时 rename 会报 EXDEV，退化为复制后删除；
 * 目标位置若有上次留下的同名缓存，先清掉再搬。
 */
function moveIntoShortTarget(targetPath, shortTarget) {
  fs.mkdirSync(shortTarget, { recursive: true })
  for (const entry of fs.readdirSync(targetPath)) {
    const from = path.join(targetPath, entry)
    const to = path.join(shortTarget, entry)
    if (fs.existsSync(to)) fs.rmSync(to, { recursive: true, force: true })
    try {
      fs.renameSync(from, to)
    } catch (error) {
      if (error.code !== 'EXDEV') throw error
      fs.cpSync(from, to, { recursive: true })
      fs.rmSync(from, { recursive: true, force: true })
    }
  }
  fs.rmdirSync(targetPath)
}

/**
 * 准备 Cargo 目标目录。
 *
 * 深工作树路径会让链接步骤报 LNK1104。无论 `src-tauri/target` 是否已存在，
 * 真实目标都放在短临时目录，并用目录联接（junction）把固定路径指过去：
 * 构建脚本按固定路径取产物，Cargo 写短路径，两边都成立。
 * 已存在的真实目录先整体迁入短路径，保留既有缓存，不再退回长路径。
 */
function prepareCargoTarget(repoRoot) {
  const consoleDir = path.join(repoRoot, 'eucli-repodesk-desktop')
  const targetPath = path.join(consoleDir, 'src-tauri', 'target')
  const shortTarget = path.join(os.tmpdir(), `eucli-rd-tauri-${shortHash(repoRoot)}`)
  if (fs.existsSync(targetPath)) {
    const stat = fs.lstatSync(targetPath)
    if (stat.isSymbolicLink()) {
      return { cargoTargetDir: fs.realpathSync(targetPath), linkCreated: false }
    }
    if (!stat.isDirectory()) {
      throw new Error(`${targetPath} 已存在但不是目录；请先清理后重试`)
    }
    moveIntoShortTarget(targetPath, shortTarget)
  } else {
    fs.mkdirSync(shortTarget, { recursive: true })
  }
  fs.symlinkSync(shortTarget, targetPath, 'junction')
  return { cargoTargetDir: shortTarget, linkCreated: true }
}

/**
 * 构建控制台桌面装配包（dev profile）。
 * 默认输出到 dist-app/v5-windows-dev/package，可用 appDir 指定其他装配包目录。
 */
export function ensureConsoleApp(repoRoot, { skipBuild = false, appDir } = {}) {
  const targetAppDir = appDir ? path.resolve(appDir) : defaultConsoleAppDir(repoRoot)
  const freshness = consoleAppStale(repoRoot, targetAppDir)
  if (freshness.stale) {
    if (skipBuild) {
      throw new Error(`桌面装配包${freshness.reason}：${targetAppDir}；请先去掉 --skip-build 完成构建`)
    }
    const schemas = snapshotTauriSchemas(repoRoot)
    const cargo = prepareCargoTarget(repoRoot)
    const env = { ...process.env }
    if (cargo.cargoTargetDir) env.CARGO_TARGET_DIR = cargo.cargoTargetDir
    try {
      runBuild('pnpm', ['--dir', path.join(repoRoot, 'eucli-repodesk-desktop'), 'run', 'build:app:dev'], {
        cwd: repoRoot,
        env,
        label: '控制台桌面装配包（dev）',
      })
    } finally {
      const restored = restoreTauriSchemas(schemas)
      if (restored.length > 0) {
        process.stdout.write(`[binaries] 已恢复被 tauri-build 改写的 schema：${restored.join('、')}\n`)
      }
    }
  }
  const executable = path.join(targetAppDir, `eucli-repodesk${EXE}`)
  requireFile(executable, '桌面装配包可执行文件')
  return { appDir: targetAppDir, executable, built: freshness.stale }
}
