#!/usr/bin/env node
// verify-property-tests 原子：串行跑 Go TestProperty* + 短时 Fuzz*、Rust gitview proptest
// 与 Console fast-check，并确认源码树没有 testdata/fuzz 或 proptest-regressions 残留。
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import { assertRepoRoot, repoRootFrom, runProcess, sanitizedEnv } from '../lib/runtime.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const factoryDir = path.join(repoRoot, 'eucli-code-factory')
const consoleDir = path.join(repoRoot, 'eucli-cf-console')
const gitviewManifest = path.join(repoRoot, 'eucli-cfd-gitview', 'Cargo.toml')

const PROPERTY_PACKAGES = [
  './internal/adapter/domain',
  './internal/branch/domain',
  './internal/port/domain',
  './internal/pr/domain',
  './internal/space/domain',
  './internal/task/domain',
  './internal/feedback/domain',
  './internal/gitview/domain',
  './internal/cli',
  './internal/console',
]

const FUZZ_TARGETS = [
  { pkg: './internal/adapter/domain', name: 'FuzzAdapterParse' },
  { pkg: './internal/branch/domain', name: 'FuzzBranchName' },
  { pkg: './internal/port/domain', name: 'FuzzPortEnsure' },
  { pkg: './internal/pr/domain', name: 'FuzzPRStateTransition' },
  { pkg: './internal/task/domain', name: 'FuzzTaskSlug' },
  { pkg: './internal/gitview/domain', name: 'FuzzGitViewCommit' },
  { pkg: './internal/cli', name: 'FuzzCLIParse' },
  { pkg: './internal/cli', name: 'FuzzMaskKey' },
]

const FUZZ_TIME = '2s'

// pnpm 在 Windows 上只有 .cmd 垫片，经 cmd.exe 调用；其余工具直接执行。
function toolCommand(command, args) {
  if (process.platform === 'win32' && command === 'pnpm') {
    return {
      command: process.env.ComSpec || 'cmd.exe',
      args: ['/d', '/s', '/c', ['pnpm.cmd', ...args].join(' ')],
    }
  }
  return { command, args }
}

async function runTool(command, args, { cwd, label, timeoutMs = 120_000 }) {
  const spec = toolCommand(command, args)
  const result = await runProcess(spec.command, spec.args, {
    cwd,
    env: { ...sanitizedEnv(), GOTOOLCHAIN: 'local' },
    label,
    timeoutMs,
  })
  return `${result.stdout}\n${result.stderr}`
}

function countMatches(text, pattern) {
  return [...text.matchAll(pattern)].length
}

function findForbiddenArtifacts(root) {
  const forbidden = []
  const skip = new Set(['.git', 'node_modules', 'target', 'dist', 'dist-app', '.dev-workspace', '.tmp'])
  const walk = dir => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      if (!entry.isDirectory()) continue
      if (skip.has(entry.name)) continue
      const full = path.join(dir, entry.name)
      if (entry.name === 'proptest-regressions') forbidden.push(full)
      if (entry.name === 'fuzz' && path.basename(dir) === 'testdata') forbidden.push(full)
      walk(full)
    }
  }
  walk(root)
  return forbidden
}

async function main() {
  const startedAt = Date.now()
  const summary = {}

  process.stdout.write('[verify-property-tests] Go TestProperty* ...\n')
  const goProperty = await runTool('go', ['test', ...PROPERTY_PACKAGES, '-run', '^TestProperty', '-count=1', '-v'], {
    cwd: factoryDir,
    label: 'go test TestProperty',
    timeoutMs: 300_000,
  })
  const propertyTests = countMatches(goProperty, /^--- PASS: (TestProperty\S+)/gm)
  if (propertyTests === 0) throw new Error('Go 属性测试一个都没有运行')
  summary.goPropertyTests = propertyTests
  process.stdout.write(`[verify-property-tests] Go TestProperty*：${propertyTests} 个通过\n`)

  let fuzzExecs = 0
  for (const target of FUZZ_TARGETS) {
    process.stdout.write(`[verify-property-tests] Go fuzz ${target.name} ...\n`)
    const output = await runTool(
      'go',
      ['test', target.pkg, '-run', '^$', '-fuzz', `^${target.name}$`, '-fuzztime', FUZZ_TIME],
      { cwd: factoryDir, label: `go fuzz ${target.name}`, timeoutMs: 180_000 },
    )
    const execs = [...output.matchAll(/execs: (\d+)/g)].map(match => Number(match[1]))
    if (execs.length === 0) throw new Error(`${target.name} 没有产生 fuzz 执行统计，疑似没有真正运行`)
    fuzzExecs += Math.max(...execs)
  }
  summary.fuzzTargets = FUZZ_TARGETS.length
  summary.fuzzExecs = fuzzExecs
  process.stdout.write(`[verify-property-tests] Go fuzz：${FUZZ_TARGETS.length} 个目标，共 ${fuzzExecs} 次执行\n`)

  process.stdout.write('[verify-property-tests] Rust gitview proptest ...\n')
  const rustTest = await runTool(
    'cargo',
    ['test', '--manifest-path', gitviewManifest, '--locked', '--', 'property'],
    { cwd: repoRoot, label: 'cargo test proptest', timeoutMs: 300_000 },
  )
  const rustPassed = Number(/test result: ok\. (\d+) passed/.exec(rustTest)?.[1] || 0)
  if (rustPassed === 0) throw new Error('Rust proptest 一个都没有运行')
  summary.rustProptest = rustPassed
  process.stdout.write(`[verify-property-tests] Rust gitview proptest：${rustPassed} 个通过\n`)

  process.stdout.write('[verify-property-tests] Console fast-check ...\n')
  const consoleTest = await runTool('pnpm', ['--dir', consoleDir, 'run', 'test:property'], {
    cwd: repoRoot,
    label: 'console test:property',
    timeoutMs: 300_000,
  })
  const consolePassed = Number(/pass (\d+)/.exec(consoleTest)?.[1] || 0)
  if (consolePassed === 0) throw new Error('Console fast-check 一个都没有运行')
  summary.consolePropertyTests = consolePassed
  process.stdout.write(`[verify-property-tests] Console fast-check：${consolePassed} 个通过\n`)

  const forbidden = findForbiddenArtifacts(repoRoot)
  if (forbidden.length > 0) {
    throw new Error(`源码树出现了 fuzz/回归语料残留：\n${forbidden.join('\n')}`)
  }
  summary.forbiddenArtifacts = 0

  summary.durationMs = Date.now() - startedAt
  process.stdout.write(`[verify-property-tests] 无 testdata/fuzz、无 proptest-regressions 残留\n`)
  process.stdout.write(`${JSON.stringify(summary)}\n`)
  process.stdout.write(`[verify-property-tests] ALL PASS（${summary.durationMs}ms）\n`)
}

main().catch(error => {
  process.stderr.write(`\nFAIL: ${error.stack || error.message}\n`)
  process.exitCode = 1
})
