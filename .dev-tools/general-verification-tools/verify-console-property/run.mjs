#!/usr/bin/env node
// verify-console-property 原子入口：复用 verify-console-light 的隔离栈清单，在租约内
// 用固定种子做确定性随机状态机交互探索，并核验租约证据、端口与工作区零污染。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

import { executeManagedAtom } from '../lib/atom.mjs'
import { binaryPaths, ensureBinaries } from '../lib/binaries.mjs'
import { assertRepoRoot, readJsonIfExists, repoRootFrom } from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const manifest = path.join(repoRoot, 'launch', 'eucli-inst-console.toml')
const harness = path.join(repoRoot, '.dev-tools', 'general-verification-tools', 'verify-console-property', 'harness.mjs')
const viteEntry = path.join(repoRoot, 'eucli-repodesk-desktop', 'node_modules', 'vite', 'bin', 'vite.js')
const REPORT_NAME = 'console-property-report.json'

const usage = `用法：node .dev-tools/general-verification-tools/verify-console-property/run.mjs [选项]

复用隔离控制台栈，用固定种子对界面做确定性随机状态机交互探索。

选项：
  --seed <n>     随机种子，默认 20261212
  --steps <n>    探索步数，默认 30
  --skip-build   跳过按需构建，直接使用已有产物
  -h, --help     显示本帮助`

export function parseArgs(argv) {
  let seed = 20261212
  let steps = 30
  let skipBuild = false
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '-h' || arg === '--help') return { help: true, seed, steps, skipBuild }
    if (arg === '--skip-build') {
      skipBuild = true
    } else if (arg === '--seed' || arg.startsWith('--seed=')) {
      const value = arg === '--seed' ? argv[++i] : arg.slice('--seed='.length)
      if (value === undefined || !/^\d+$/.test(value)) throw new Error('--seed 需要非负整数')
      seed = Number(value)
    } else if (arg === '--steps' || arg.startsWith('--steps=')) {
      const value = arg === '--steps' ? argv[++i] : arg.slice('--steps='.length)
      if (value === undefined || !/^\d+$/.test(value)) throw new Error('--steps 需要正整数')
      steps = Number(value)
    } else {
      throw new Error(`未知参数：${arg}`)
    }
  }
  if (!Number.isInteger(seed) || seed < 0 || seed > 0xffffffff) throw new Error('--seed 应在 0～4294967295 之间')
  if (!Number.isInteger(steps) || steps < 1 || steps > 500) throw new Error('--steps 应在 1～500 之间')
  return { help: false, seed, steps, skipBuild }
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
  const summary = await executeManagedAtom({
    repoRoot,
    label: 'verify-console-property',
    manifest,
    vars: { binDir: binaryPaths(repoRoot).dir },
    command: [
      process.execPath,
      harness,
      'verify',
      '--seed',
      String(options.seed),
      '--steps',
      String(options.steps),
    ],
    build: () => {
      process.stdout.write('[verify-console-property] 构建真实产物 ...\n')
      ensureBinaries(repoRoot, { skipBuild: options.skipBuild })
    },
  })

  const evidenceDir = summary.evidence
  assert.ok(evidenceDir, 'eucli-inst 必须返回证据目录')
  const reportPath = path.join(evidenceDir, REPORT_NAME)
  const report = readJsonIfExists(reportPath)
  assert.ok(report, `租约证据缺少 ${REPORT_NAME}：${reportPath}`)
  assert.equal(report.ok, true, `交互探索未通过：${report.error || '未知原因'}`)
  assert.equal(report.seed, options.seed, '证据里的种子与请求不一致')
  assert.equal(report.steps, options.steps, '证据里的步数与请求不一致')
  assert.equal(report.actions.length, options.steps, '证据里的动作数与步数不一致')
  assert.equal(report.plaintextLeaks, 0, '页面出现了明文 Key 泄露')
  const diagnostics = report.diagnostics || {}
  const errors = (diagnostics.consoleErrors?.length || 0) + (diagnostics.pageErrors?.length || 0) + (diagnostics.logErrors?.length || 0)
  assert.equal(errors, 0, `页面存在 ${errors} 条错误日志`)
  const missing = (report.coverage?.required || []).filter(id => !(report.coverage?.visited || []).includes(id))
  assert.deepEqual(missing, [], `随机探索没有覆盖全部状态：${missing.join('、')}`)

  process.stdout.write(`[verify-console-property] 种子 ${report.seed}，${report.steps} 步，耗时 ${report.durationMs}ms\n`)
  process.stdout.write(
    `[verify-console-property] 覆盖 ${report.coverage.visited.length}/${report.coverage.required.length}，console error 0，pageerror 0，明文 Key 泄露 0\n`,
  )
  process.stdout.write(`[verify-console-property] 证据：${reportPath}\n`)
  process.stdout.write('[verify-console-property] ALL PASS\n')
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
