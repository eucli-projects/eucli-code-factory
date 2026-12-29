#!/usr/bin/env node
// verify-console-desktop-silent 原子入口：装配包缺失或陈旧时自动构建，
// 再在 eucli-inst 租约内以零可见窗口姿态启动桌面应用并验证 WebView2 CDP。
import assert from 'node:assert/strict'
import path from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { executeManagedAtom } from '../lib/atom.mjs'
import { defaultConsoleAppDir, ensureConsoleApp } from '../lib/binaries.mjs'
import { assertRepoRoot, repoRootFrom } from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const manifest = path.join(repoRoot, 'launch', 'eucli-inst-console-desktop.toml')
const harness = path.join(repoRoot, '.dev-tools', 'general-verification-tools', 'verify-console-desktop-silent', 'harness.mjs')

const usage = `用法：node .dev-tools/general-verification-tools/verify-console-desktop-silent/run.mjs [选项]

在 eucli-inst 租约内静默启动桌面装配包，验证 WebView2 CDP、真实 Go 侧车与零可见窗口。

选项：
  --skip-build           跳过装配包构建，直接使用已有产物
  --app-dir <目录>       使用指定装配包目录（默认 eucli-repodesk-desktop/dist-app/v5-windows-dev/package）
  -h, --help             显示本帮助`

export function parseArgs(argv) {
  const options = { skipBuild: false, appDir: '', help: false }
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '--skip-build') options.skipBuild = true
    else if (arg === '-h' || arg === '--help') options.help = true
    else if (arg === '--app-dir') {
      const value = argv[i + 1]
      if (!value) throw new Error('--app-dir 缺少路径')
      options.appDir = path.resolve(value)
      i += 1
    } else if (arg.startsWith('--app-dir=')) {
      options.appDir = path.resolve(arg.slice('--app-dir='.length))
    } else {
      throw new Error(`未知参数：${arg}`)
    }
  }
  return options
}

async function main() {
  const options = parseArgs(process.argv.slice(2))
  if (options.help) {
    process.stdout.write(`${usage}\n`)
    return
  }
  const appDir = options.appDir || defaultConsoleAppDir(repoRoot)
  let staged
  await executeManagedAtom({
    repoRoot,
    label: 'verify-console-desktop-silent',
    manifest,
    vars: { appDir },
    command: [process.execPath, harness, 'verify'],
    build: () => {
      process.stdout.write('[verify-console-desktop-silent] 检查并按需构建桌面装配包 ...\n')
      staged = ensureConsoleApp(repoRoot, { skipBuild: options.skipBuild, appDir })
      process.stdout.write(
        `[verify-console-desktop-silent] 装配包${staged.built ? '已重建' : '无需重建'}：${staged.appDir}\n`,
      )
    },
  })
  assert.equal(staged.appDir, appDir, '装配包目录与清单变量必须一致')
}

const isDirectRun =
  process.argv[1] !== undefined &&
  pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url

if (isDirectRun) {
  main().catch(error => {
    process.stderr.write(`\nFAIL: ${error.stack || error.message}\n`)
    process.exitCode = 1
  })
}
