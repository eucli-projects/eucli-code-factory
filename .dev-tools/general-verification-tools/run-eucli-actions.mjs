#!/usr/bin/env node
// 根 eucli-run.json 的薄串行动作编排器：按声明顺序执行动作，失败立即中断并透传非零退出码。
// 经 shell 执行命令字符串，保留命令里的 glob 引号，交给 node --test 等工具自行展开。
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(scriptDir, '..', '..')
const defaultManifest = path.join(repoRoot, 'eucli-run.json')

const usage = `用法：node .dev-tools/general-verification-tools/run-eucli-actions.mjs <动作>... [选项]

按给定顺序串行执行根 eucli-run.json 中声明的动作；任一动作失败立即中断。

选项：
  --manifest <路径>  指定动作清单，默认仓库根 eucli-run.json
  --list             列出全部动作
  -h, --help         显示本帮助`

function parseArgs(argv) {
  const actions = []
  let manifest = defaultManifest
  let list = false
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '-h' || arg === '--help') return { help: true, actions, manifest, list }
    if (arg === '--list') {
      list = true
    } else if (arg === '--manifest') {
      const value = argv[i + 1]
      if (!value) throw new Error('--manifest 缺少路径')
      manifest = path.resolve(value)
      i += 1
    } else if (arg.startsWith('--manifest=')) {
      manifest = path.resolve(arg.slice('--manifest='.length))
    } else if (arg.startsWith('-')) {
      throw new Error(`未知参数：${arg}`)
    } else {
      actions.push(arg)
    }
  }
  return { help: false, actions, manifest, list }
}

function loadActions(manifestPath) {
  const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf8'))
  const actions = manifest.actions
  if (!actions || typeof actions !== 'object' || Array.isArray(actions)) {
    throw new Error(`${manifestPath} 缺少 actions 对象`)
  }
  return actions
}

function commandOf(action) {
  if (typeof action === 'string') return action.trim()
  if (action && typeof action === 'object' && typeof action.command === 'string') return action.command.trim()
  return ''
}

function main() {
  let options
  try {
    options = parseArgs(process.argv.slice(2))
  } catch (error) {
    process.stderr.write(`${String(error?.message || error)}\n\n${usage}\n`)
    process.exit(2)
  }
  if (options.help) {
    process.stdout.write(`${usage}\n`)
    return
  }
  let actions
  try {
    actions = loadActions(options.manifest)
  } catch (error) {
    process.stderr.write(`读取动作清单失败：${String(error?.message || error)}\n`)
    process.exit(2)
  }
  if (options.list) {
    for (const [name, action] of Object.entries(actions)) {
      process.stdout.write(`${name}\t${commandOf(action)}\n`)
    }
    return
  }
  if (options.actions.length === 0) {
    process.stderr.write(`没有指定动作。\n\n${usage}\n`)
    process.exit(2)
  }
  for (const name of options.actions) {
    if (!(name in actions)) {
      process.stderr.write(`动作 ${name} 不存在；可用：${Object.keys(actions).join('、')}\n`)
      process.exit(2)
    }
    const command = commandOf(actions[name])
    if (command === '') {
      process.stderr.write(`动作 ${name} 的命令为空\n`)
      process.exit(2)
    }
    process.stdout.write(`\n==> ${name}\n${command}\n`)
    const result = spawnSync(command, { cwd: repoRoot, stdio: 'inherit', shell: true, windowsHide: true })
    if (result.error) {
      process.stdout.write(`FAIL ${name}（无法执行：${result.error.message}）\n`)
      process.exit(1)
    }
    if (result.status !== 0) {
      process.stdout.write(`FAIL ${name}（退出码 ${result.status ?? 'unknown'}）\n`)
      process.exit(result.status || 1)
    }
    process.stdout.write(`PASS ${name}\n`)
  }
}

main()
