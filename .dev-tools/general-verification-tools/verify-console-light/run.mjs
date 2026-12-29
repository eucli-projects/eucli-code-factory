#!/usr/bin/env node
// verify-console-light 原子入口：按需构建真实产物，在 eucli-inst 租约内拉起
// 隔离 eucli-rdd、真实控制台后台与 Vite，再用无头浏览器经原生 CDP 验证界面。
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { executeManagedAtom } from '../lib/atom.mjs'
import { binaryPaths, ensureBinaries } from '../lib/binaries.mjs'
import { assertRepoRoot, repoRootFrom } from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const manifest = path.join(repoRoot, 'launch', 'eucli-inst-console.toml')
const harness = path.join(repoRoot, '.dev-tools', 'general-verification-tools', 'verify-console-light', 'harness.mjs')
const viteEntry = path.join(repoRoot, 'eucli-repodesk-desktop', 'node_modules', 'vite', 'bin', 'vite.js')

const usage = `用法：node .dev-tools/general-verification-tools/verify-console-light/run.mjs [选项]

在 eucli-inst 租约内启动隔离 eucli-rdd、真实控制台后台与 Vite，用无头浏览器验证全部页面。

选项：
  --skip-build  跳过按需构建，直接使用已有产物
  -h, --help    显示本帮助`

export function parseArgs(argv) {
  let skipBuild = false
  for (const arg of argv) {
    if (arg === '--skip-build') skipBuild = true
    else if (arg === '-h' || arg === '--help') return { help: true, skipBuild }
    else throw new Error(`未知参数：${arg}`)
  }
  return { help: false, skipBuild }
}

async function main() {
  const options = parseArgs(process.argv.slice(2))
  if (options.help) {
    process.stdout.write(`${usage}\n`)
    return
  }
  if (!fs.existsSync(viteEntry)) {
    throw new Error(`缺少 ${viteEntry}；请先在 eucli-repodesk-desktop 执行 pnpm install`)
  }
  await executeManagedAtom({
    repoRoot,
    label: 'verify-console-light',
    manifest,
    vars: { binDir: binaryPaths(repoRoot).dir },
    command: [process.execPath, harness, 'verify'],
    build: () => {
      process.stdout.write('[verify-console-light] 构建真实产物 ...\n')
      ensureBinaries(repoRoot, { skipBuild: options.skipBuild })
    },
  })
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
