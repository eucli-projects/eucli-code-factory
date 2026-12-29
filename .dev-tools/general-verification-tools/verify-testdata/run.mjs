#!/usr/bin/env node
// verify-testdata 原子入口：按需构建真实产物，在 eucli-inst 租约内生成并装载
// showcase / faults 数据集，跑完生成器契约自检、CLI 一致性、控制台目检与故障拒收，
// 最后核验端口关闭、本次租约释放、租约进程退净与源码工作区一致。
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { executeManagedAtom } from '../lib/atom.mjs'
import { binaryPaths, ensureBinaries } from '../lib/binaries.mjs'
import { isPortOpen, listProcesses } from '../lib/process-probe.mjs'
import {
  activeLeases,
  assertRepoRoot,
  gitStatus,
  readJsonIfExists,
  repoRootFrom,
  writeJsonEvidence,
} from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const manifest = path.join(repoRoot, 'launch', 'eucli-inst-testdata.toml')
const harness = path.join(repoRoot, '.dev-tools', 'general-verification-tools', 'verify-testdata', 'harness.mjs')
const viteEntry = path.join(repoRoot, 'eucli-repodesk-desktop', 'node_modules', 'vite', 'bin', 'vite.js')

const usage = `用法：node .dev-tools/general-verification-tools/verify-testdata/run.mjs [选项]

在 eucli-inst 租约内生成 showcase / faults 数据集，验证 CLI 数据一致性、控制台展示与故障样本拒收。

选项：
  --skip-build  跳过按需构建，直接使用已有产物
  -h, --help    显示本帮助`

function parseArgs(argv) {
  let skipBuild = false
  for (const arg of argv) {
    if (arg === '--skip-build') skipBuild = true
    else if (arg === '-h' || arg === '--help') return { help: true, skipBuild }
    else throw new Error(`未知参数：${arg}`)
  }
  return { help: false, skipBuild }
}

/**
 * 托管运行结束后，把收尾硬核验结果补进租约报告。
 * 这些断言本身已在 verifyManagedFinish 中执行过；这里记录可复查的事实。
 */
async function finalizeReport(summary, startedAt, repoBefore) {
  if (!summary.evidence) return
  const reportFile = path.join(summary.evidence, 'testdata-report.json')
  const report = readJsonIfExists(reportFile)
  if (!report) return
  const portsClosed = {}
  for (const [name, port] of Object.entries(summary.ports || {})) {
    portsClosed[name] = !(await isPortOpen(port))
  }
  const tag = String(summary.leaseId || '').toLowerCase()
  const leftovers = tag
    ? listProcesses().filter(entry => entry.path.toLowerCase().includes(tag))
    : []
  report.cleanup = {
    portsClosed,
    leaseReleased: !activeLeases().some(item => item.leaseId === summary.leaseId),
    leaseProcessesGone: leftovers.length === 0,
    leaseProcesses: leftovers.map(entry => `${entry.pid}:${entry.path}`),
    repoUnchanged: gitStatus(repoRoot) === repoBefore,
    checkedAt: new Date().toISOString(),
  }
  report.durationMs = Date.now() - startedAt
  writeJsonEvidence(summary.evidence, 'testdata-report.json', report)
  process.stdout.write(`[verify-testdata] 收尾报告：${path.join(summary.evidence, 'testdata-report.json')}\n`)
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
  const startedAt = Date.now()
  const repoBefore = gitStatus(repoRoot)
  const summary = await executeManagedAtom({
    repoRoot,
    label: 'verify-testdata',
    manifest,
    vars: { binDir: binaryPaths(repoRoot).dir },
    command: [process.execPath, harness, 'verify'],
    build: () => {
      process.stdout.write('[verify-testdata] 构建真实产物 ...\n')
      ensureBinaries(repoRoot, { skipBuild: options.skipBuild })
    },
  })
  await finalizeReport(summary, startedAt, repoBefore)
  process.stdout.write(`[verify-testdata] ALL PASS（${((Date.now() - startedAt) / 1000).toFixed(1)}s）\n`)
}

main().catch(error => {
  process.stderr.write(`\nFAIL: ${error.stack || error.message}\n`)
  process.exitCode = 1
})
