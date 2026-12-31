#!/usr/bin/env node
// 前端与 Rust 静态检查插槽原子：按独立工具链并发执行 Rust（gitview + console-tauri）与前端 TypeScript/ESLint 静态项。
// Go 静态门禁统一由 .dev-tools/cmd/verify-static-lint 覆盖（含 .dev-tools、eucli-repodesk 与 .dev-tools/release/eucli-rdd）。
// 逐项打印 PASS/FAIL；任一项失败立即以非零退出码结束。
import { spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { resolveCargoTargetDir, restoreTauriSchemas, snapshotTauriSchemas } from '../lib/binaries.mjs'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(scriptDir, '..', '..', '..')
const consoleDir = path.join(repoRoot, 'eucli-repodesk-desktop')
const gitviewDir = path.join(repoRoot, 'eucli-rdd-gitview')
const consoleTauriDir = path.join(consoleDir, 'src-tauri')
const gitviewManifest = path.join(gitviewDir, 'Cargo.toml')
const consoleTauriManifest = path.join(consoleTauriDir, 'Cargo.toml')

const node = process.execPath
const cargo = process.env.CARGO_BIN || 'cargo'
const IS_WINDOWS = process.platform === 'win32'

const TAURI_SIDECAR_NAMES = [
  'eucli-repodesk-backend',
  'eucli-rdd',
  'eucli-rdd-gitview',
]

// 每个 Rust crate 独立按路径长度解析目标目录：短路径（如云端 CI）直接落位 crate 原生 target 命中 rust-cache，
// 仅 Windows 超长深工作树路径分流到短临时目录防 LNK1104。
const gitviewCargoEnv = {
  ...process.env,
  CARGO_TARGET_DIR: resolveCargoTargetDir(gitviewDir, {
    prefix: 'eucli-rd-gitview',
    envVar: 'EUCLI_GITVIEW_CARGO_TARGET_DIR',
  }),
}
const tauriCargoEnv = {
  ...process.env,
  CARGO_TARGET_DIR: resolveCargoTargetDir(consoleTauriDir, { prefix: 'eucli-rd-tauri' }),
}

export const steps = [
  {
    name: 'clippy:gitview',
    group: 'gitview',
    command: cargo,
    args: ['clippy', '--manifest-path', gitviewManifest, '--locked', '--all-targets', '--', '-D', 'warnings'],
    cwd: repoRoot,
    env: gitviewCargoEnv,
  },
  {
    name: 'fmt:gitview',
    group: 'gitview',
    command: cargo,
    args: ['fmt', '--manifest-path', gitviewManifest, '--check'],
    cwd: repoRoot,
  },
  {
    name: 'clippy:console-tauri',
    group: 'tauri',
    command: cargo,
    args: ['clippy', '--manifest-path', consoleTauriManifest, '--all-targets', '--', '-D', 'warnings'],
    cwd: repoRoot,
    env: tauriCargoEnv,
    withTauriPlaceholders: true,
  },
  {
    name: 'console:check-api',
    group: 'console',
    command: node,
    args: ['scripts/check-api-types.mjs'],
    cwd: consoleDir,
  },
  {
    name: 'console:typecheck',
    group: 'console',
    command: node,
    args: ['node_modules/typescript/lib/tsc.js', '--noEmit'],
    cwd: consoleDir,
  },
  {
    name: 'console:eslint',
    group: 'console',
    command: node,
    args: ['node_modules/eslint/bin/eslint.js', '.'],
    cwd: consoleDir,
  },
]

const usage = `用法：node .dev-tools/general-verification-tools/verify-app-lint/run.mjs [--only <项>]...

并发执行独立工具链的前端与 Rust 静态检查项（Go 静态门禁由 .dev-tools/cmd/verify-static-lint 覆盖）：
${steps.map(step => `  ${step.name}`).join('\n')}

选项：
  --only <项>  只运行指定项，可重复
  -h, --help   显示本帮助`

function detectHostTriple() {
  const result = spawnSync('rustc', ['-vV'], { encoding: 'utf8', windowsHide: true })
  if (result.error) {
    throw new Error(`无法执行 rustc -vV：${result.error.message}`)
  }
  if (result.status !== 0) {
    throw new Error(`rustc -vV 退出码 ${result.status}：${result.stderr}`)
  }
  const match = /^host:\s*(\S+)$/m.exec(result.stdout)
  if (!match) {
    throw new Error('无法从 rustc -vV 输出中解析 host 三元组')
  }
  return match[1]
}

export function ensurePlaceholderFile(filePath, content, createdFiles, createdDirs) {
  if (fs.existsSync(filePath)) return
  const missingDirs = []
  let dir = path.dirname(filePath)
  while (!fs.existsSync(dir)) {
    missingDirs.push(dir)
    dir = path.dirname(dir)
  }
  for (const missingDir of missingDirs.reverse()) {
    fs.mkdirSync(missingDir)
    createdDirs.push(missingDir)
  }
  fs.writeFileSync(filePath, content)
  createdFiles.push(filePath)
}

export function removeCreatedPlaceholders(createdFiles, createdDirs) {
  for (const filePath of [...createdFiles].reverse()) {
    fs.rmSync(filePath, { force: true })
  }
  for (const dir of [...createdDirs].reverse()) {
    if (fs.existsSync(dir) && fs.readdirSync(dir).length === 0) {
      fs.rmdirSync(dir)
    }
  }
}

// Tauri 的编译期配置校验要求 frontendDist 与 externalBin 文件存在；
// 仅在缺失时放置临时占位并在结束后彻底清理，避免静态检查触发重编译或污染工作区。
async function withConsoleTauriPlaceholders(fn) {
  const createdFiles = []
  const createdDirs = []
  try {
    const suffix = IS_WINDOWS ? '.exe' : ''
    const hostTriple = detectHostTriple()
    ensurePlaceholderFile(
      path.join(consoleDir, 'dist', 'index.html'),
      '<!doctype html><html><body>verify-app-lint placeholder</body></html>\n',
      createdFiles,
      createdDirs,
    )
    for (const baseName of TAURI_SIDECAR_NAMES) {
      ensurePlaceholderFile(
        path.join(consoleDir, 'src-tauri', 'binaries', `${baseName}-${hostTriple}${suffix}`),
        '',
        createdFiles,
        createdDirs,
      )
    }
    return await fn()
  } finally {
    removeCreatedPlaceholders(createdFiles, createdDirs)
  }
}

function runChildBuffered(command, args, cwd, env) {
  return new Promise(resolve => {
    const child = spawn(command, args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true })
    const outChunks = []
    const errChunks = []
    child.stdout.on('data', chunk => outChunks.push(chunk))
    child.stderr.on('data', chunk => errChunks.push(chunk))
    child.on('error', error => {
      resolve({ error, status: 1, stdout: Buffer.concat(outChunks), stderr: Buffer.concat(errChunks) })
    })
    child.on('close', code => {
      resolve({ error: null, status: code ?? 1, stdout: Buffer.concat(outChunks), stderr: Buffer.concat(errChunks) })
    })
  })
}

export function parseArgs(argv = []) {
  const only = []
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '-h' || arg === '--help') return { help: true, only }
    if (arg === '--only') {
      const value = argv[i + 1]
      if (!value) throw new Error('--only 缺少项名')
      only.push(value)
      i += 1
    } else if (arg.startsWith('--only=')) {
      const value = arg.slice('--only='.length)
      if (!value) throw new Error('--only 缺少项名')
      only.push(value)
    } else {
      throw new Error(`未知参数：${arg}`)
    }
  }
  return { help: false, only }
}

export function selectSteps(only = [], allSteps = steps) {
  if (only.length === 0) return allSteps
  const known = new Set(allSteps.map(step => step.name))
  for (const name of only) {
    if (!known.has(name)) throw new Error(`未知静态项：${name}\n可选：${[...known].join('、')}`)
  }
  return allSteps.filter(step => only.includes(step.name))
}

/** 静态项失败：保留原始退出码，交由统一出口恢复被构建触碰的文件。 */
class StepFailure extends Error {
  constructor(message, exitCode) {
    super(message)
    this.exitCode = exitCode
  }
}

async function runGroup(groupSteps) {
  for (const step of groupSteps) {
    const execute = () => runChildBuffered(step.command, step.args, step.cwd, step.env || process.env)
    const result = step.withTauriPlaceholders ? await withConsoleTauriPlaceholders(execute) : await execute()
    if (result.stdout.length > 0) process.stdout.write(result.stdout)
    if (result.stderr.length > 0) process.stderr.write(result.stderr)
    if (result.error) {
      throw new StepFailure(`FAIL ${step.name}（无法执行 ${step.command}：${result.error.message}）`, 1)
    }
    if (result.status !== 0) {
      throw new StepFailure(`FAIL ${step.name}（退出码 ${result.status}）`, result.status || 1)
    }
    process.stdout.write(`PASS ${step.name}\n`)
  }
}

function groupStepsByToolchain(selected) {
  const byGroup = new Map()
  for (const step of selected) {
    const key = step.group || step.name
    if (!byGroup.has(key)) byGroup.set(key, [])
    byGroup.get(key).push(step)
  }
  return [...byGroup.values()]
}

export async function main(argv = process.argv.slice(2)) {
  const options = parseArgs(argv)
  if (options.help) {
    process.stdout.write(`${usage}\n`)
    return 0
  }
  const selected = selectSteps(options.only)
  const groups = groupStepsByToolchain(selected)
  // tauri-build（clippy:console-tauri）会重写已跟踪的 schema 文件；
  // 静态检查不得改变工作区，检查结束后按快照恢复。
  const schemas = snapshotTauriSchemas(repoRoot)
  try {
    const settled = await Promise.allSettled(groups.map(group => runGroup(group)))
    const failed = settled.find(item => item.status === 'rejected')
    if (failed) throw failed.reason
    return 0
  } finally {
    const restored = restoreTauriSchemas(schemas)
    if (restored.length > 0) {
      process.stdout.write(`RESTORE tauri-schemas（${restored.length} 个文件）\n`)
    }
  }
}

const isDirectRun =
  process.argv[1] !== undefined &&
  pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url

if (isDirectRun) {
  main()
    .then(code => {
      process.exitCode = code
    })
    .catch(error => {
      if (error instanceof StepFailure) {
        process.stderr.write(`${error.message}\n`)
        process.exitCode = error.exitCode
      } else {
        process.stderr.write(`${String(error?.message || error)}\n\n${usage}\n`)
        process.exitCode = 2
      }
    })
}
