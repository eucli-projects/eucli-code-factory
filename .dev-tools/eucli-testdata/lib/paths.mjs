// 输出目录的强路径防线：拒绝空路径、源码树内/包含源码树的目录、系统目录、
// 用户主目录本身、宿主机 eucli-cfd 数据目录与已存在的普通文件。
//
// 判定一律先规范到真实路径：目标尚不存在时，取最近的已存在祖先做 realpath，
// 再把剩余段接回去。这样父目录上的符号链接/目录联接无法把生成内容带出防线。
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { spawnSync } from 'node:child_process'

import { UsageError } from './errors.mjs'

/** 从某个起点向上找到含 eucli-run.json 与 Go 模块的仓库根。 */
export function findRepoRoot(start) {
  let dir = path.resolve(start)
  for (;;) {
    const manifest = path.join(dir, 'eucli-run.json')
    const module = path.join(dir, 'eucli-code-factory', 'go.mod')
    if (fs.existsSync(manifest) && fs.existsSync(module)) return dir
    const parent = path.dirname(dir)
    if (parent === dir) throw new Error(`无法从 ${start} 向上找到仓库根（缺少 eucli-run.json 或 eucli-code-factory/go.mod）`)
    dir = parent
  }
}

/** 平台相关的路径归一：Windows 大小写不敏感。 */
export function normalizePath(value, platform = process.platform) {
  const resolved = path.resolve(value)
  return platform === 'win32' ? resolved.toLowerCase() : resolved
}

/** child 是否等于 parent 或位于 parent 之内。 */
export function isWithin(parent, child, platform = process.platform) {
  const rel = path.relative(normalizePath(parent, platform), normalizePath(child, platform))
  return rel === '' || (rel !== '..' && !rel.startsWith(`..${path.sep}`) && !path.isAbsolute(rel))
}

/** 取真实路径：目标不存在时对最近已存在的祖先做 realpath，再接回剩余段。 */
export function realPathOf(value) {
  let current = path.resolve(value)
  const tail = []
  for (;;) {
    if (fs.existsSync(current)) {
      const real = fs.realpathSync.native ? fs.realpathSync.native(current) : fs.realpathSync(current)
      return path.join(real, ...tail)
    }
    const parent = path.dirname(current)
    if (parent === current) return path.join(current, ...tail)
    tail.unshift(path.basename(current))
    current = parent
  }
}

function systemDirs(platform, env) {
  if (platform === 'win32') {
    return [env.SystemRoot, env.ProgramFiles, env['ProgramFiles(x86)'], env.ProgramData]
      .filter(Boolean)
      .map(dir => path.resolve(dir))
  }
  return ['/etc', '/usr', '/bin', '/sbin', '/lib', '/lib64', '/boot', '/dev', '/proc', '/sys', '/var', '/opt']
}

function optionList(value) {
  return Array.isArray(value) ? value.filter(Boolean) : []
}

/**
 * 校验并返回可安全使用的输出目录（不创建它）。
 *
 * hostDataDirs 由 detectHostDataDirs 探测，测试可直接注入，避免依赖本机进程状态。
 */
export function resolveSafeOutput(raw, {
  repoRoot,
  hostDataDirs = [],
  home = os.homedir(),
  platform = process.platform,
  env = process.env,
} = {}) {
  if (typeof raw !== 'string' || raw.trim() === '') {
    throw new UsageError('必须用 --out 指定输出目录，且不能为空')
  }
  if (raw.includes('\0')) throw new UsageError('输出目录不能包含 NUL 字符')
  if (!repoRoot) throw new Error('resolveSafeOutput 缺少 repoRoot')

  const target = realPathOf(raw)
  const repo = realPathOf(repoRoot)
  const homeDir = home ? realPathOf(home) : ''
  const hostDirs = optionList(hostDataDirs).map(dir => realPathOf(dir))
  const forbidden = systemDirs(platform, env).map(dir => realPathOf(dir))
  const root = path.parse(target).root

  if (normalizePath(target, platform) === normalizePath(root, platform)) {
    throw new UsageError(`输出目录不能是文件系统根目录：${target}`)
  }
  if (isWithin(repo, target, platform)) {
    throw new UsageError(`输出目录不能位于源码仓库内部：${target}`)
  }
  if (isWithin(target, repo, platform)) {
    throw new UsageError(`输出目录不能包含源码仓库根：${target}`)
  }
  if (homeDir && normalizePath(target, platform) === normalizePath(homeDir, platform)) {
    throw new UsageError(`输出目录不能是用户主目录本身：${target}`)
  }
  if (homeDir && isWithin(target, homeDir, platform)) {
    throw new UsageError(`输出目录不能包含用户主目录：${target}`)
  }
  for (const dir of hostDirs) {
    if (isWithin(dir, target, platform) || isWithin(target, dir, platform)) {
      throw new UsageError(`输出目录不能与宿主机 eucli-cfd 数据目录重叠：${target}（数据目录 ${dir}）`)
    }
  }
  for (const dir of forbidden) {
    if (isWithin(dir, target, platform)) {
      throw new UsageError(`输出目录不能位于系统目录内：${target}（${dir}）`)
    }
    if (isWithin(target, dir, platform)) {
      throw new UsageError(`输出目录不能包含系统目录：${target}（${dir}）`)
    }
  }

  if (fs.existsSync(target)) {
    const stat = fs.lstatSync(target)
    if (stat.isSymbolicLink()) {
      throw new UsageError(`输出目录不能是符号链接或目录联接：${target}`)
    }
    if (!stat.isDirectory()) {
      throw new UsageError(`输出路径已存在且不是目录：${target}`)
    }
  }
  return target
}

/** 读取命令行里的 --data 取值；没有时按程序同级的 data 目录处理。 */
function dataDirFromCommandLine(executable, commandLine, platform) {
  const match = /(?:^|\s)--data(?:=|\s+)(?:"([^"]+)"|'([^']+)'|(\S+))/.exec(String(commandLine || ''))
  if (match) {
    const value = match[1] || match[2] || match[3]
    if (value) return path.resolve(path.dirname(executable || '.'), value)
  }
  return executable ? path.join(path.dirname(executable), 'data') : ''
}

function parseWindowsProcesses() {
  const script = [
    'Get-CimInstance Win32_Process |',
    "Where-Object { $_.Name -eq 'eucli-cfd.exe' } |",
    'Select-Object ProcessId,ExecutablePath,CommandLine |',
    'ConvertTo-Json -Compress',
  ].join(' ')
  const encoded = Buffer.from(script, 'utf16le').toString('base64')
  const result = spawnSync(
    process.env.EUCLI_CF_POWERSHELL || 'powershell.exe',
    ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-EncodedCommand', encoded],
    { encoding: 'utf8', windowsHide: true, maxBuffer: 8 * 1024 * 1024 },
  )
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(String(result.stderr || '').trim() || `PowerShell 退出码 ${result.status}`)
  const text = String(result.stdout || '').trim()
  if (text === '') return []
  const parsed = JSON.parse(text)
  const rows = Array.isArray(parsed) ? parsed : [parsed]
  return rows.map(row => ({
    executable: row.ExecutablePath ? String(row.ExecutablePath) : '',
    commandLine: row.CommandLine ? String(row.CommandLine) : '',
  }))
}

function parsePosixProcesses() {
  const result = spawnSync('ps', ['-axo', 'args='], { encoding: 'utf8' })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(`ps 退出码 ${result.status}`)
  return String(result.stdout || '')
    .split(/\r?\n/)
    .filter(line => /(^|[/\\])eucli-cfd(\s|$)/.test(line))
    .map(line => {
      const executable = line.trim().split(/\s+/)[0]
      return { executable, commandLine: line }
    })
}

/**
 * 探测本机正在运行的 eucli-cfd 数据目录（只读）。
 * 排除源码仓库与系统临时目录内的进程，避免把验证用临时服务器当成宿主机服务。
 */
export function detectHostDataDirs({
  repoRoot,
  platform = process.platform,
  tmpRoot = os.tmpdir(),
} = {}) {
  try {
    const processes = platform === 'win32' ? parseWindowsProcesses() : parsePosixProcesses()
    const dirs = []
    for (const entry of processes) {
      if (!entry.executable) continue
      if (isWithin(repoRoot, entry.executable, platform)) continue
      const dir = dataDirFromCommandLine(entry.executable, entry.commandLine, platform)
      if (!dir) continue
      const seen = dirs.some(item => normalizePath(item, platform) === normalizePath(dir, platform))
      if (seen) continue
      if (isWithin(tmpRoot, dir, platform)) continue
      dirs.push(dir)
    }
    return { dirs, warning: '' }
  } catch (error) {
    return { dirs: [], warning: `无法探测宿主机 eucli-cfd 数据目录：${error.message}` }
  }
}
