#!/usr/bin/env node
// 静态密钥扫描薄封装：把 gitleaks 的 dir/staged/git 三种模式统一成可读的 PASS/FAIL。
// 强制 --redact 与 --no-banner，报告只输出规则与位置，不输出任何凭据原文。
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(scriptDir, '..', '..', '..')
const configPath = path.join(repoRoot, '.gitleaks.toml')
const modes = ['dir', 'staged', 'git']

const usage = `用法：node .dev-tools/general-verification-tools/verify-secret-scan/run.mjs [dir] [staged] [git] [--source <路径>]

模式：
  dir      扫描工作区文件（默认）
  staged   扫描已暂存的改动
  git      扫描 Git 历史
  不指定模式时依次执行 dir、staged、git 三项。

选项：
  --source <路径>  扫描目标，默认仓库根目录
  -h, --help       显示本帮助`

function parseArgs(argv) {
  const options = { requested: [], source: repoRoot, help: false }
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    if (arg === '-h' || arg === '--help') {
      options.help = true
    } else if (arg === '--source') {
      const value = argv[i + 1]
      if (!value) throw new Error('--source 缺少路径')
      options.source = path.resolve(value)
      i += 1
    } else if (arg.startsWith('--source=')) {
      options.source = path.resolve(arg.slice('--source='.length))
    } else if (modes.includes(arg)) {
      if (!options.requested.includes(arg)) options.requested.push(arg)
    } else {
      throw new Error(`未知参数：${arg}`)
    }
  }
  if (options.requested.length === 0) options.requested = [...modes]
  return options
}

function gitleaksCommand(mode, source, reportPath) {
  const flags = [
    '--no-banner',
    '--redact',
    '--config',
    configPath,
    '--report-format',
    'json',
    '--report-path',
    reportPath,
    // 泄漏由报告计数判定；退出码只表示扫描本身是否成功。
    '--exit-code',
    '0',
  ]
  if (mode === 'dir') return ['dir', ...flags, source]
  if (mode === 'staged') return ['git', '--staged', ...flags, source]
  return ['git', ...flags, source]
}

function readFindings(reportPath) {
  if (!fs.existsSync(reportPath)) return []
  const text = fs.readFileSync(reportPath, 'utf8').trim()
  if (text === '') return []
  const findings = JSON.parse(text)
  if (!Array.isArray(findings)) throw new Error('gitleaks 报告不是数组')
  return findings
}

function describeFinding(finding) {
  const file = String(finding.File ?? '未知文件')
  const line = String(finding.StartLine ?? '?')
  const rule = String(finding.RuleID ?? '未知规则')
  return `${rule} ${file}:${line}`
}

function runMode(mode, source) {
  const workDir = fs.mkdtempSync(path.join(os.tmpdir(), 'eucli-secret-scan-'))
  const reportPath = path.join(workDir, 'report.json')
  try {
    const binary = process.env.GITLEAKS_BIN || 'gitleaks'
    const result = spawnSync(binary, gitleaksCommand(mode, source, reportPath), {
      encoding: 'utf8',
      windowsHide: true,
      maxBuffer: 64 * 1024 * 1024,
    })
    if (result.error) {
      return { ok: false, message: `无法运行 ${binary}：${result.error.message}` }
    }
    if (result.status !== 0) {
      const stderr = String(result.stderr || '').trim()
      return { ok: false, message: `gitleaks 退出码 ${result.status}${stderr ? `：${stderr}` : ''}` }
    }
    const findings = readFindings(reportPath)
    if (findings.length > 0) {
      const details = findings.map(describeFinding).join('；')
      return { ok: false, message: `${findings.length} 处泄漏：${details}` }
    }
    return { ok: true, message: '0 leaks' }
  } catch (error) {
    return { ok: false, message: String(error?.message || error) }
  } finally {
    fs.rmSync(workDir, { recursive: true, force: true })
  }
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
  if (!fs.existsSync(configPath)) {
    process.stderr.write(`找不到 gitleaks 配置：${configPath}\n`)
    process.exit(2)
  }
  let failed = false
  for (const mode of options.requested) {
    const result = runMode(mode, options.source)
    if (result.ok) {
      process.stdout.write(`PASS secret-scan:${mode}（${result.message}）\n`)
    } else {
      failed = true
      process.stdout.write(`FAIL secret-scan:${mode}（${result.message}）\n`)
    }
  }
  process.exit(failed ? 1 : 0)
}

main()
