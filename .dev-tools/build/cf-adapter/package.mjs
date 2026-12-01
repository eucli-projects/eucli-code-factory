// 正式打包入口：在本脚本所在的工作树里构建并打包，全部中间产物与成品写入工作树内被忽略的 .release-build\，
// 依赖（Go 模块、控制台的 node_modules）由本脚本自己准备。只有成功结束时才向 stdout 写一行紧凑 JSON；
// 全部过程日志写 stderr。通常由 run-ephemeral.mjs 在临时分支的工作树里调用，退役该分支时产物随之清理。
import { spawn, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import fssync from 'node:fs'
import fsp from 'node:fs/promises'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'

const releaseModuleDir = '.dev-tools/release/eucli-cfd'
// 打包对象是本脚本所在的工作树：脚本位于 <工作树>/.dev-tools/build/cf-adapter/。
const worktreeRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
// 构建输出目录，相对工作树根；必须被工作树的 .gitignore 忽略。
const BUILD_DIR = '.release-build'

function consolePaths(ctx) {
  const consoleDir = path.join(ctx.worktree, 'eucli-cf-console')
  const libDir = path.join(consoleDir, 'scripts', 'lib')
  return {
    consoleDir,
    lib: name => pathToFileURL(path.join(libDir, name)).href,
  }
}
// fw-app.build.json 里的来源路径以 eucli-cf-console 为基准；CARGO_TARGET_DIR 重定向后，
// src-tauri/target/ 之下的产物改到 release-cargo-target 下解析。
const CARGO_TARGET_PREFIX = 'src-tauri/target/'
const SERVER_APP_ID = 'eucli-code-factory'
const MODES = ['server', 'console']

function log(message) {
  process.stderr.write(`[package] ${message}\n`)
}

function fail(message) {
  throw new Error(message)
}

function resolveContext() {
  // 检查目录内的一个探针路径：.gitignore 为 CRLF 且含空行时，git 对「目录/」形式的 check-ignore 会误报为已忽略，
  // 对目录内路径的判断才与 git status 一致。
  const ignored = gitRun(worktreeRoot, ['check-ignore', '-q', '--', `${BUILD_DIR}/.ignore-probe`])
  if (ignored.status !== 0) fail(`${BUILD_DIR}/ 没有被 .gitignore 忽略：构建输出会污染工作树`)
  return { worktree: worktreeRoot, buildDir: path.join(worktreeRoot, BUILD_DIR) }
}

function parseJsonOutput(text, label) {
  const trimmed = String(text || '').trim()
  if (!trimmed) fail(`${label} 没有输出 JSON`)
  try {
    return JSON.parse(trimmed)
  } catch (error) {
    fail(`${label} 的输出不是合法 JSON：${error.message}`)
  }
}

function requireStringField(value, field, label) {
  const text = String(value ?? '').trim()
  if (!text) fail(`${label} 缺少字段 ${field}`)
  return text
}

function runCommand(command, args, { cwd, env }) {
  log(`> ${command} ${args.join(' ')}`)
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true })
    let stdout = ''
    child.stdout.setEncoding('utf8')
    child.stdout.on('data', chunk => { stdout += chunk })
    child.stderr.setEncoding('utf8')
    child.stderr.on('data', chunk => process.stderr.write(chunk))
    child.on('error', reject)
    child.on('close', code => resolve({ code: code ?? -1, stdout }))
  })
}

function sha256FileHex(filePath) {
  return new Promise((resolve, reject) => {
    const hash = createHash('sha256')
    const stream = fssync.createReadStream(filePath)
    stream.on('error', reject)
    stream.on('data', chunk => hash.update(chunk))
    stream.on('end', () => resolve(hash.digest('hex')))
  })
}

async function resetDir(dir) {
  await fsp.rm(dir, { recursive: true, force: true })
  await fsp.mkdir(dir, { recursive: true })
}

async function copyEntry(source, target) {
  const stat = await fsp.stat(source).catch(error => {
    fail(`缺少打包输入 ${source}：${error.message}`)
  })
  if (stat.isDirectory()) {
    await fsp.rm(target, { recursive: true, force: true })
    await fsp.mkdir(path.dirname(target), { recursive: true })
    await fsp.cp(source, target, { recursive: true })
    return
  }
  if (!stat.isFile()) fail(`打包输入不是文件或目录：${source}`)
  await fsp.mkdir(path.dirname(target), { recursive: true })
  await fsp.copyFile(source, target)
}

// ---------- 工作树卫生：打包前后比对，只还原/清理本次构建新产生的改动 ----------

function gitRun(worktree, args) {
  const res = spawnSync('git', ['-C', worktree, ...args], {
    stdio: ['ignore', 'pipe', 'pipe'],
    windowsHide: true,
    encoding: 'utf8',
  })
  if (res.error) fail(`执行 git ${args.join(' ')} 失败：${res.error.message}`)
  return res
}

// 解析 git status --porcelain=v1 -z：每条记录 "XY 路径"，改名/复制记录后跟一条原路径。
function parseStatus(output) {
  const entries = []
  const fields = String(output || '').split('\u0000')
  for (let index = 0; index < fields.length; index += 1) {
    const field = fields[index]
    if (field.length < 4) continue
    const code = field.slice(0, 2)
    entries.push({ code, path: field.slice(3).replace(/\/+$/, '') })
    if (code[0] === 'R' || code[0] === 'C') index += 1
  }
  return entries
}

// 记录工作树里已跟踪改动与非忽略的未跟踪条目，用来区分「本次构建新产生的」与「原本就有的」。
function snapshotWorktree(worktree) {
  const res = gitRun(worktree, ['status', '--porcelain=v1', '-z', '--untracked-files=normal'])
  if (res.status !== 0) fail(`读取工作树状态失败：${res.stderr.trim()}`)
  return parseStatus(res.stdout)
}

function worktreePathSet(entries) {
  return new Set(entries.map(entry => entry.path))
}

function restoreNewEntries(worktree, entries) {
  for (const entry of entries) {
    const absolute = path.join(worktree, entry.path)
    if (entry.code === '??') {
      fssync.rmSync(absolute, { recursive: true, force: true })
      continue
    }
    const res = gitRun(worktree, ['checkout', '--', entry.path])
    if (res.status !== 0) {
      fail(`还原被构建工具改写的已跟踪文件失败：${entry.path}（${res.stderr.trim()}）`)
    }
  }
}

function assertWorktreeUnchanged(worktree, before) {
  const after = snapshotWorktree(worktree)
  const expected = worktreePathSet(before)
  const actual = worktreePathSet(after)
  const unexpected = [...actual].filter(item => !expected.has(item))
  const missing = [...expected].filter(item => !actual.has(item))
  if (unexpected.length > 0 || missing.length > 0) {
    fail([
      '打包后工作树出现了构建残留：',
      ...unexpected.map(item => `  新增 ${item}`),
      ...missing.map(item => `  丢失 ${item}`),
    ].join('\n'))
  }
}

// ---------- server：go 正式构建 + 基础压缩包 ----------

async function packageServer(ctx) {
  const releaseOutDir = path.join(ctx.buildDir, 'release-out')
  const goCacheDir = path.join(ctx.buildDir, 'release-go-cache')
  const tmpDir = path.join(ctx.buildDir, 'release-tmp')
  await resetDir(releaseOutDir)
  await fsp.mkdir(goCacheDir, { recursive: true })
  await resetDir(tmpDir)

  const env = {
    ...process.env,
    GOCACHE: goCacheDir,
    TEMP: tmpDir,
    TMP: tmpDir,
  }
  const pack = await runCommand(
    'go',
    ['-C', releaseModuleDir, 'run', './cmd/pack', '-repo', ctx.worktree, '-out', releaseOutDir],
    { cwd: ctx.worktree, env },
  )
  if (pack.code !== 0) fail(`go run ./cmd/pack 失败（退出码 ${pack.code}）`)

  const artifact = parseJsonOutput(pack.stdout, 'cmd/pack')
  const zipName = requireStringField(artifact.zipName, 'zipName', 'cmd/pack')
  const version = requireStringField(artifact.version, 'version', 'cmd/pack')
  const reportedSha = requireStringField(artifact.sha256, 'sha256', 'cmd/pack')
  const zipPath = path.resolve(String(artifact.zipPath || ''))
  if (path.basename(zipPath) !== zipName) fail(`cmd/pack 的 zipPath 与 zipName 不一致：${zipPath} / ${zipName}`)
  const relative = path.relative(releaseOutDir, zipPath)
  if (relative.startsWith('..') || path.isAbsolute(relative)) {
    fail(`cmd/pack 的成品没有落在 release-out 内：${zipPath}`)
  }
  if (!fs.existsSync(zipPath)) fail(`cmd/pack 报告的成品不存在：${zipPath}`)
  const sha256 = await sha256FileHex(zipPath)
  if (sha256 !== reportedSha) fail(`成品摘要与 cmd/pack 报告不一致：${zipPath}`)

  for (const entry of await fsp.readdir(releaseOutDir)) {
    if (entry !== zipName) await fsp.rm(path.join(releaseOutDir, entry), { recursive: true, force: true })
  }
  return {
    appId: SERVER_APP_ID,
    version,
    zipName,
    zipPath,
    sha256,
    sizeBytes: fssync.statSync(zipPath).size,
  }
}

// ---------- console：真实 Release 编译 + 装配 + 确定性 ZIP ----------

function resolveReleaseInput(appDir, cargoTargetDir, fromRel, label) {
  const normalized = String(fromRel).replaceAll('\\', '/')
  const candidates = []
  if (normalized.startsWith(CARGO_TARGET_PREFIX)) {
    candidates.push(path.join(cargoTargetDir, normalized.slice(CARGO_TARGET_PREFIX.length)))
  }
  candidates.push(path.join(appDir, normalized))
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) return candidate
  }
  fail(`release 构建产物不存在：${label}（查找过：${candidates.join('、')}）`)
}

// 运行期应用清单：字段与 v5-app-packaging.mjs 的 buildRuntimeManifest 保持一致。
function buildRuntimeManifest(config, version) {
  return {
    type: config.type,
    id: config.id,
    name: config.name,
    description: config.description,
    version,
    package: {
      windowsExecutable: config.executable,
      icon: config.icon,
    },
    commands: config.commands.map(command => ({ id: command.id, title: command.title })),
  }
}

async function validateStagedPackage(packageRoot, config, manifest, lib) {
  const executable = path.join(packageRoot, manifest.package.windowsExecutable)
  if (!fs.existsSync(executable)) fail(`windowsExecutable 不存在：${manifest.package.windowsExecutable}`)
  const icon = path.join(packageRoot, manifest.package.icon)
  if (!fs.existsSync(icon)) fail(`icon 不存在：${manifest.package.icon}`)
  if (!fs.existsSync(path.join(packageRoot, 'fw-app.json'))) fail('staging 目录缺少 fw-app.json')
  if (fs.existsSync(path.join(packageRoot, 'data'))) fail('程序包根目录不允许包含保留数据目录：data')
  const artifact = await import(lib('v5-app-artifact-validation.mjs'))
  await artifact.validateV5AppWindowsExecutableMetadata(config, 'release', executable)
  return executable
}

// 按锁文件安装控制台依赖；pnpm 自带的全局仓库以硬链接在各工作树间共享同一份包。
async function installConsoleDeps(consoleDir) {
  const pnpm = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm'
  log(`> ${pnpm} install --frozen-lockfile（${consoleDir}）`)
  const res = spawnSync(pnpm, ['install', '--frozen-lockfile', '--config.confirmModulesPurge=false'], {
    cwd: consoleDir,
    stdio: ['ignore', 2, 2],
    windowsHide: true,
    shell: process.platform === 'win32',
  })
  if (res.error) fail(`执行 pnpm install 失败：${res.error.message}`)
  if (res.status !== 0) fail(`pnpm install 失败（退出码 ${res.status}）`)
}

async function packageConsole(ctx) {
  const paths = consolePaths(ctx)
  await installConsoleDeps(paths.consoleDir)
  const packaging = await import(paths.lib('v5-app-packaging.mjs'))
  const zipLib = await import(paths.lib('v5-app-zip.mjs'))
  const envPolicy = await import(paths.lib('tauri-build-env-policy.mjs'))

  const config = await packaging.loadAppConfig()
  const version = await packaging.loadV5AppVersion(config)
  const profile = config.profiles.release

  const cargoTargetDir = path.join(ctx.buildDir, 'release-cargo-target')
  const goCacheDir = path.join(ctx.buildDir, 'release-go-cache')
  const stageDir = path.join(ctx.buildDir, 'release-stage')
  const packageRoot = path.join(stageDir, 'package')
  const releaseOutDir = path.join(ctx.buildDir, 'release-out')
  const tmpDir = path.join(ctx.buildDir, 'release-tmp')

  await fsp.mkdir(cargoTargetDir, { recursive: true })
  await fsp.mkdir(goCacheDir, { recursive: true })
  await resetDir(stageDir)
  await resetDir(releaseOutDir)
  await resetDir(tmpDir)

  const buildEnv = envPolicy.isolatedV5AppTauriBuildEnv({
    ...process.env,
    CARGO_TARGET_DIR: cargoTargetDir,
    GOCACHE: goCacheDir,
    TEMP: tmpDir,
    TMP: tmpDir,
  })
  await packaging.run(profile.buildCommand.command, profile.buildCommand.args, config.appDir, { env: buildEnv })

  await fsp.mkdir(packageRoot, { recursive: true })
  for (const file of profile.files) {
    const source = resolveReleaseInput(config.appDir, cargoTargetDir, file.from, `profiles.release.files ${file.from}`)
    await copyEntry(source, path.join(packageRoot, file.to.replaceAll('/', path.sep)))
  }

  const manifest = buildRuntimeManifest(config, version)
  await fsp.writeFile(path.join(packageRoot, 'fw-app.json'), `${JSON.stringify(manifest, null, 2)}\n`, 'utf8')
  await validateStagedPackage(packageRoot, config, manifest, paths.lib)

  const zipName = `${config.id}-${version}-windows.zip`
  const zipPath = path.join(releaseOutDir, zipName)
  zipLib.packZipDirectory(packageRoot, zipPath)
  const sha256 = await sha256FileHex(zipPath)

  return {
    appId: config.id,
    version,
    zipName,
    zipPath,
    sha256,
    sizeBytes: fssync.statSync(zipPath).size,
    stageDir,
  }
}

// 构建链会在工作树里生成 dist/、dist-app/、.tmp/、src-tauri/target/、src-tauri/binaries/ 等中间产物；
// node_modules 是依赖目录，保留不动。
const CONSOLE_BUILD_RESIDUE = [
  'dist',
  'dist-app',
  '.tmp',
  path.join('src-tauri', 'target'),
  path.join('src-tauri', 'binaries'),
]

async function cleanConsoleWorktree(appDir) {
  for (const rel of CONSOLE_BUILD_RESIDUE) {
    await fsp.rm(path.join(appDir, rel), { recursive: true, force: true })
  }
}

async function runMode(mode) {
  if (!MODES.includes(mode)) fail(`用法：node .dev-tools/build/cf-adapter/package.mjs <${MODES.join('|')}>`)
  const ctx = resolveContext()
  const before = snapshotWorktree(ctx.worktree)
  let result = null
  let failure = null
  try {
    result = mode === 'server' ? await packageServer(ctx) : await packageConsole(ctx)
  } catch (error) {
    failure = error
  }
  try {
    // 仅保留 release-out/<zipName>：缓存、中间目录与工作树产物一律清掉，再核对工作树与打包前一致。
    for (const rel of ['release-go-cache', 'release-cargo-target', 'release-stage', 'release-tmp']) {
      await fsp.rm(path.join(ctx.buildDir, rel), { recursive: true, force: true })
    }
    if (mode === 'console') await cleanConsoleWorktree(consolePaths(ctx).consoleDir)
    const expected = worktreePathSet(before)
    const fresh = snapshotWorktree(ctx.worktree).filter(entry => !expected.has(entry.path))
    if (fresh.length > 0) {
      log(`清理构建在工作树留下的产物：${fresh.map(entry => entry.path).join('、')}`)
      restoreNewEntries(ctx.worktree, fresh)
    }
    assertWorktreeUnchanged(ctx.worktree, before)
  } catch (cleanupError) {
    failure = failure ? new Error(`${failure.message}\n${cleanupError.message}`) : cleanupError
  }
  if (failure) throw failure
  process.stdout.write(`${JSON.stringify(result)}\n`)
}

await runMode(String(process.argv[2] || '').trim()).catch(error => {
  log(`打包失败：${error instanceof Error ? error.message : String(error)}`)
  process.exitCode = 1
})
