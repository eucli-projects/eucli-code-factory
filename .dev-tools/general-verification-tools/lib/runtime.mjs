// 验证原子的公共运行时：仓库根断言、Git 工作区快照、eucli-inst 租约核验、
// 环境变量清洗、子进程执行与结构化证据落盘。零第三方依赖。
import { spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

/** 由本文件位置推导仓库根；lib 位于 .dev-tools/general-verification-tools/lib。 */
export function repoRootFrom(importMetaUrl) {
  return path.resolve(path.dirname(fileURLToPath(importMetaUrl)), '..', '..', '..')
}

/** 断言目录确实是本仓库根，避免在错误目录里申请租约或写证据。 */
export function assertRepoRoot(repoRoot) {
  const required = ['eucli-run.json', 'eucli-code-factory/go.mod', 'eucli-cfd-gitview/Cargo.toml']
  const missing = required.filter(rel => !fs.existsSync(path.join(repoRoot, rel)))
  if (missing.length > 0) {
    throw new Error(`不是 eucli-code-factory 仓库根（缺少 ${missing.join('、')}）：${repoRoot}`)
  }
  return repoRoot
}

/** 清理继承环境里的宿主机连接变量，返回新的环境对象。 */
export function sanitizedEnv(overrides = {}) {
  const env = {}
  for (const [key, value] of Object.entries(process.env)) {
    if (key.startsWith('EUCLI_CF_')) continue
    env[key] = value
  }
  return { ...env, ...overrides }
}

// ---------------------------------------------------------------------------
// Git 工作区
// ---------------------------------------------------------------------------

/** 返回 `git status --porcelain` 原文；空串表示干净。 */
export function gitStatus(repoRoot) {
  return runSyncText('git', ['status', '--porcelain'], { cwd: repoRoot, label: 'git status' })
}

/** 断言前后快照一致；不一致时列出差异。 */
export function assertGitUnchanged(before, after, label = '源码工作区') {
  if (before === after) return
  const describe = (text, prefix) =>
    text
      .split(/\r?\n/)
      .filter(Boolean)
      .map(line => `${prefix} ${line}`)
      .join('\n') || `${prefix} <干净>`
  throw new Error(`${label}在验证前后不一致：\n${describe(before, '验证前')}\n${describe(after, '验证后')}`)
}

function runSyncText(command, args, { cwd, label }) {
  const result = spawnSync(command, args, { cwd, encoding: 'utf8', windowsHide: true })
  if (result.error) throw new Error(`${label} 无法执行：${result.error.message}`)
  if (result.status !== 0) {
    throw new Error(`${label} 退出码 ${result.status}：${String(result.stderr || '').trim()}`)
  }
  return String(result.stdout || '')
}

// ---------------------------------------------------------------------------
// eucli-inst 租约台账
// ---------------------------------------------------------------------------

/** 调用 eucli-inst 并解析 `--json` 输出。 */
export function eucliInstJson(args, { cwd } = {}) {
  const binary = process.env.EUCLI_INST_BIN || 'eucli-inst'
  const result = spawnSync(binary, [...args, '--json'], {
    cwd,
    encoding: 'utf8',
    windowsHide: true,
    env: process.env,
  })
  if (result.error) throw new Error(`无法运行 ${binary}：${result.error.message}`)
  const text = String(result.stdout || '').trim()
  let parsed
  try {
    parsed = JSON.parse(text)
  } catch {
    throw new Error(`${binary} ${args.join(' ')} 的输出不是 JSON：${text || '<空>'}`)
  }
  if (!parsed || parsed.ok !== true) {
    const message = parsed?.error?.message || '未知错误'
    throw new Error(`${binary} ${args.join(' ')} 失败（${parsed?.error?.code || 'UNKNOWN'}）：${message}`)
  }
  return parsed.data
}

/** 返回 eucli-inst 当前的活跃租约清单。 */
export function activeLeases() {
  const data = eucliInstJson(['ls'])
  if (!Array.isArray(data)) throw new Error(`eucli-inst ls 返回了非数组：${JSON.stringify(data)}`)
  return data
}

/** 返回 eucli-inst 当前的活跃租约数。 */
export function activeLeaseCount() {
  return activeLeases().length
}

/**
 * 等待本次验证的租约释放；释放与台账刷新之间有短暂异步窗口。
 * 只认自己的租约：同一台机器上还可能有别的会话持有的租约，它们不属于本次验证，也不应影响结论。
 */
export async function waitForLeaseReleased(leaseId, { timeoutMs = 15_000, intervalMs = 200 } = {}) {
  if (!leaseId) throw new Error('缺少租约 ID，无法核验释放状态')
  const deadline = Date.now() + timeoutMs
  let leases = activeLeases()
  while (Date.now() < deadline) {
    if (!leases.some(item => item.leaseId === leaseId)) return
    await new Promise(resolve => setTimeout(resolve, intervalMs))
    leases = activeLeases()
  }
  const stuck = leases.filter(item => item.leaseId === leaseId)
  throw new Error(`租约 ${leaseId} 在 ${timeoutMs}ms 内没有释放：${JSON.stringify(stuck)}`)
}

// ---------------------------------------------------------------------------
// 子进程
// ---------------------------------------------------------------------------

/**
 * 运行一个前台子进程并收集输出。
 * 超时或取消时结束整棵进程树；失败时把输出附在错误里。
 */
export function runProcess(command, args, {
  cwd,
  env = process.env,
  timeoutMs = 120_000,
  label = command,
  allowFailure = false,
} = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, {
      cwd,
      env,
      windowsHide: true,
      stdio: ['ignore', 'pipe', 'pipe'],
    })
    let stdout = ''
    let stderr = ''
    let settled = false
    const timer = setTimeout(() => {
      settle(new Error(`${label} 超时（${timeoutMs}ms）\nstdout:\n${stdout.trimEnd()}\nstderr:\n${stderr.trimEnd()}`), -1)
      child.kill()
    }, timeoutMs)
    const settle = (error, code) => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      if (error) reject(error)
      else resolve({ code, stdout, stderr })
    }
    child.stdout.on('data', chunk => { stdout += chunk })
    child.stderr.on('data', chunk => { stderr += chunk })
    child.on('error', error => settle(new Error(`${label} 无法启动：${error.message}`), -1))
    child.on('close', code => {
      if ((code ?? 0) === 0 || allowFailure) settle(null, code ?? -1)
      else settle(new Error(`${label} 失败（退出码 ${code}）\nstdout:\n${stdout.trimEnd()}\nstderr:\n${stderr.trimEnd()}`), code ?? -1)
    })
  })
}

/** 启动一个常驻子进程，stdout/stderr 写入日志文件。 */
export function spawnLogged(command, args, { cwd, env = process.env, logPath, label = command } = {}) {
  if (logPath) fs.mkdirSync(path.dirname(logPath), { recursive: true })
  const out = logPath ? fs.openSync(logPath, 'a') : 'ignore'
  const child = spawn(command, args, {
    cwd,
    env,
    windowsHide: true,
    stdio: ['ignore', out, out],
  })
  if (logPath) fs.closeSync(out)
  child.on('error', error => {
    process.stderr.write(`[${label}] 启动失败：${error.message}\n`)
  })
  return child
}

/** 读取日志文件尾部若干行。 */
export function tailFile(filePath, lines = 40) {
  try {
    const text = fs.readFileSync(filePath, 'utf8')
    return text.split(/\r?\n/).slice(-lines).join('\n')
  } catch {
    return ''
  }
}

// ---------------------------------------------------------------------------
// 证据与报告
// ---------------------------------------------------------------------------

/** 原子写入 JSON 证据；目录不存在时创建。 */
export function writeJsonEvidence(dir, name, payload) {
  if (!dir) return ''
  fs.mkdirSync(dir, { recursive: true })
  const target = path.join(dir, name)
  const tmp = `${target}.tmp`
  fs.writeFileSync(tmp, `${JSON.stringify(payload, null, 2)}\n`, 'utf8')
  fs.renameSync(tmp, target)
  return target
}

/** 读取 JSON 文件；不存在时返回 undefined。 */
export function readJsonIfExists(filePath) {
  if (!fs.existsSync(filePath)) return undefined
  return JSON.parse(fs.readFileSync(filePath, 'utf8'))
}

/**
 * 逐个执行验证步骤并打印 PASS/FAIL。
 * 失败时仍会写入证据，再把错误抛给调用方决定退出码。
 */
export class Reporter {
  constructor(name, { evidenceDir = '' } = {}) {
    this.name = name
    this.evidenceDir = evidenceDir
    this.steps = []
    this.startedAt = new Date().toISOString()
  }

  log(message) {
    process.stdout.write(`[${this.name}] ${message}\n`)
  }

  async step(label, action) {
    this.log(`${label} ...`)
    const started = Date.now()
    try {
      const value = await action()
      this.steps.push({ label, ok: true, durationMs: Date.now() - started })
      this.log(`${label}: PASS`)
      return value
    } catch (error) {
      const message = String(error?.message || error)
      this.steps.push({ label, ok: false, durationMs: Date.now() - started, error: message })
      this.log(`${label}: FAIL`)
      throw error
    }
  }

  /** 记录额外事实（端口、路径、ID），不参与 PASS/FAIL。 */
  fact(name, value) {
    this.steps.push({ label: `fact:${name}`, value, at: new Date().toISOString() })
  }

  finish(extra = {}) {
    const report = {
      atom: this.name,
      ok: this.steps.every(step => step.ok !== false),
      startedAt: this.startedAt,
      finishedAt: new Date().toISOString(),
      steps: this.steps,
      ...extra,
    }
    if (this.evidenceDir) {
      const written = writeJsonEvidence(this.evidenceDir, `${this.name}.evidence.json`, report)
      this.log(`证据已写入 ${written}`)
    }
    return report
  }

  fail(error) {
    this.finish({ error: String(error?.message || error) })
  }
}

/** 把程序退出码收口成 process.exitCode，便于 finally 中清理后再退出。 */
export function setExitCodeFrom(error) {
  process.exitCode = 1
  process.stderr.write(`\nFAIL: ${String(error?.stack || error?.message || error)}\n`)
}
