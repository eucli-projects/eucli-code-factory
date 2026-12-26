#!/usr/bin/env node
// 统一静态检查原子：串行执行 Go、Rust 与前端 TypeScript 的全部静态项。
// 逐项打印 PASS/FAIL；失败立即中断并以非零退出码结束。
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

import { restoreTauriSchemas, snapshotTauriSchemas } from '../lib/binaries.mjs'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(scriptDir, '..', '..', '..')
const factoryDir = path.join(repoRoot, 'eucli-code-factory')
const releaseDir = path.join(repoRoot, '.dev-tools', 'release', 'eucli-cfd')
const consoleDir = path.join(repoRoot, 'eucli-cf-console')
const gitviewManifest = path.join(repoRoot, 'eucli-cfd-gitview', 'Cargo.toml')
const consoleTauriManifest = path.join(consoleDir, 'src-tauri', 'Cargo.toml')
const golangciConfig = path.join(repoRoot, '.golangci.yml')

const node = process.execPath
const golangciLint = process.env.GOLANGCI_LINT_BIN || 'golangci-lint'
const cargo = process.env.CARGO_BIN || 'cargo'

// Windows 上工作树路径可能过长，Cargo 的链接步骤会报 LNK1104。
// 目标目录按仓库根路径取短哈希放在系统临时目录，既不写死本机路径，也能复用编译缓存。
const cargoTargetDir =
  process.env.CARGO_TARGET_DIR ||
  path.join(os.tmpdir(), `eucli-cf-cargo-${createHash('sha256').update(repoRoot).digest('hex').slice(0, 12)}`)
const cargoEnv = { ...process.env, CARGO_TARGET_DIR: cargoTargetDir }

const steps = [
  {
    name: 'golangci-lint:core',
    command: golangciLint,
    args: ['run', '--config', golangciConfig, './...'],
    cwd: factoryDir,
  },
  {
    name: 'golangci-lint:release-tools',
    command: golangciLint,
    args: ['run', '--config', golangciConfig, './...'],
    cwd: releaseDir,
  },
  {
    name: 'clippy:gitview',
    command: cargo,
    args: ['clippy', '--manifest-path', gitviewManifest, '--locked', '--all-targets', '--', '-D', 'warnings'],
    cwd: repoRoot,
    env: cargoEnv,
  },
  {
    name: 'fmt:gitview',
    command: cargo,
    args: ['fmt', '--manifest-path', gitviewManifest, '--check'],
    cwd: repoRoot,
  },
  {
    name: 'clippy:console-tauri',
    command: cargo,
    args: ['clippy', '--manifest-path', consoleTauriManifest, '--all-targets', '--', '-D', 'warnings'],
    cwd: repoRoot,
    env: cargoEnv,
    prepare: prepareConsoleTauri,
  },
  {
    name: 'console:check-api',
    command: node,
    args: ['scripts/check-api-types.mjs'],
    cwd: consoleDir,
  },
  {
    name: 'console:typecheck',
    command: node,
    args: ['node_modules/typescript/lib/tsc.js', '--noEmit'],
    cwd: consoleDir,
  },
  {
    name: 'console:eslint',
    command: node,
    args: ['node_modules/eslint/bin/eslint.js', '.'],
    cwd: consoleDir,
  },
]

const usage = `用法：node .dev-tools/general-verification-tools/verify-static-lint/run.mjs [--only <项>]...

串行执行以下静态项，任一项失败立即中断：
${steps.map(step => `  ${step.name}`).join('\n')}

选项：
  --only <项>  只运行指定项，可重复
  -h, --help   显示本帮助`

// Tauri 的编译期配置要求前端产物与全部随包内置二进制（控制台后台 + eucli-cfd + eucli-cfd-gitview）就位；缺失时先显式补齐，再进入 Clippy。
function prepareConsoleTauri() {
  const binariesDir = path.join(consoleDir, 'src-tauri', 'binaries')
  const files = fs.existsSync(binariesDir) ? fs.readdirSync(binariesDir) : []
  const requiredPrefixes = [
    'eucli-code-factory-console-backend-',
    'eucli-cfd-',
    'eucli-cfd-gitview-',
  ]
  const hasAllSidecars = requiredPrefixes.every(prefix => files.some(name => name.startsWith(prefix)))
  if (!hasAllSidecars) {
    process.stdout.write('PREP clippy:console-tauri（缺少内置二进制，先执行 scripts/build-backend.mjs）\n')
    requireSuccess(runChild(node, ['scripts/build-backend.mjs'], consoleDir, process.env), '构建控制台内置二进制')
  }
  if (!fs.existsSync(path.join(consoleDir, 'dist', 'index.html'))) {
    process.stdout.write('PREP clippy:console-tauri（缺少前端产物，先执行 vite build）\n')
    requireSuccess(runChild(node, ['node_modules/vite/bin/vite.js', 'build'], consoleDir, process.env), '构建控制台前端')
  }
}

function requireSuccess(result, what) {
  if (result.error) throw new Error(`${what}失败：${result.error.message}`)
  if (result.status !== 0) throw new Error(`${what}失败：退出码 ${result.status}`)
}

function runChild(command, args, cwd, env) {
  return spawnSync(command, args, { cwd, env, stdio: 'inherit', windowsHide: true })
}

function parseArgs(argv) {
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
      only.push(arg.slice('--only='.length))
    } else {
      throw new Error(`未知参数：${arg}`)
    }
  }
  return { help: false, only }
}

function selectSteps(only) {
  if (only.length === 0) return steps
  const known = new Set(steps.map(step => step.name))
  for (const name of only) {
    if (!known.has(name)) throw new Error(`未知静态项：${name}\n可选：${[...known].join('、')}`)
  }
  return steps.filter(step => only.includes(step.name))
}

/** 静态项失败：保留原始退出码，交由统一出口恢复被构建触碰的文件。 */
class StepFailure extends Error {
  constructor(message, exitCode) {
    super(message)
    this.exitCode = exitCode
  }
}

function main() {
  let options
  try {
    options = parseArgs(process.argv.slice(2))
    if (options.help) {
      process.stdout.write(`${usage}\n`)
      return
    }
    const selected = selectSteps(options.only)
    // tauri-build（clippy:console-tauri）会重写已跟踪的 schema 文件；
    // 静态检查不得改变工作区，检查结束后按快照恢复。
    const schemas = snapshotTauriSchemas(repoRoot)
    try {
      for (const step of selected) {
        if (step.prepare) step.prepare()
        const result = runChild(step.command, step.args, step.cwd, step.env || process.env)
        if (result.error) {
          throw new StepFailure(`FAIL ${step.name}（无法执行 ${step.command}：${result.error.message}）`, 1)
        }
        if (result.status !== 0) {
          throw new StepFailure(`FAIL ${step.name}（退出码 ${result.status}）`, result.status || 1)
        }
        process.stdout.write(`PASS ${step.name}\n`)
      }
    } finally {
      const restored = restoreTauriSchemas(schemas)
      if (restored.length > 0) {
        process.stdout.write(`RESTORE tauri-schemas（${restored.length} 个文件）\n`)
      }
    }
  } catch (error) {
    if (error instanceof StepFailure) {
      process.stderr.write(`${error.message}\n`)
      process.exit(error.exitCode)
    }
    process.stderr.write(`${String(error?.message || error)}\n\n${usage}\n`)
    process.exit(2)
  }
}

main()
