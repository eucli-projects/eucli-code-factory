#!/usr/bin/env node
// verify-inst-server 原子入口：按需构建真实产物，在 eucli-inst 租约内跑完
// 服务端鉴权、CLI 工作流与 GitView 实机验证，最后核验端口、租约与工作区。
import path from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { executeManagedAtom } from '../lib/atom.mjs'
import { binaryPaths, ensureBinaries } from '../lib/binaries.mjs'
import { assertRepoRoot, repoRootFrom } from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const manifest = path.join(repoRoot, 'launch', 'eucli-inst-server.toml')
const harness = path.join(repoRoot, '.dev-tools', 'general-verification-tools', 'verify-inst-server', 'server-harness.mjs')

const usage = `用法：node .dev-tools/general-verification-tools/verify-inst-server/run.mjs [选项]

在 eucli-inst 租约内启动隔离的 eucli-rdd + eucli-rdd-gitview，验证鉴权、CLI 工作流与 GitView。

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
  await executeManagedAtom({
    repoRoot,
    label: 'verify-inst-server',
    manifest,
    vars: { binDir: binaryPaths(repoRoot).dir },
    command: [process.execPath, harness, 'verify'],
    build: () => {
      process.stdout.write('[verify-inst-server] 构建真实产物 ...\n')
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
