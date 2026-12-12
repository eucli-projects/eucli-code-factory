// 验证原子的统一收口：同一套 eucli-inst 托管调用、端口关闭核验、本次租约释放与工作区前后比对。
// 三个 run.mjs 只保留各自的构建准备与用法说明。
import assert from 'node:assert/strict'
import process from 'node:process'
import { spawn } from 'node:child_process'

import {
  activeLeases,
  assertGitUnchanged,
  gitStatus,
  sanitizedEnv,
  waitForLeaseReleased,
} from './runtime.mjs'
import { listProcesses, waitForPortClosed } from './process-probe.mjs'

/** 启动 `eucli-inst run ... --json -- <command>`，转发被测命令输出并解析结果。 */
export function runManagedProcess({
  repoRoot,
  manifest,
  vars = {},
  command,
  timeoutMs = 30 * 60 * 1000,
}) {
  const args = ['run', '--repo', repoRoot, '--manifest', manifest]
  for (const [key, value] of Object.entries(vars)) args.push('--var', `${key}=${value}`)
  args.push('--json', '--', ...command)
  return new Promise((resolve, reject) => {
    const binary = process.env.EUCLI_INST_BIN || 'eucli-inst'
    const child = spawn(binary, args, {
      cwd: repoRoot,
      env: sanitizedEnv(),
      windowsHide: true,
      stdio: ['ignore', 'pipe', 'pipe'],
    })
    let stdout = ''
    let stderr = ''
    const timer = setTimeout(() => {
      child.kill()
      reject(new Error(`eucli-inst run 超时（${Math.round(timeoutMs / 60_000)} 分钟）`))
    }, timeoutMs)
    child.stdout.on('data', chunk => { stdout += chunk })
    child.stderr.on('data', chunk => {
      stderr += chunk
      process.stderr.write(chunk)
    })
    child.on('error', error => {
      clearTimeout(timer)
      reject(new Error(`无法运行 ${binary}：${error.message}`))
    })
    child.on('close', code => {
      clearTimeout(timer)
      const text = stdout.trim()
      let payload
      try {
        payload = JSON.parse(text)
      } catch {
        reject(new Error(`${binary} run 的输出不是 JSON（退出码 ${code}）：${text || '<空>'}\n${stderr.trimEnd()}`))
        return
      }
      if (payload.ok !== true) {
        reject(new Error(`${binary} run 失败（${payload.error?.code || 'UNKNOWN'}）：${payload.error?.message || '未知错误'}`))
        return
      }
      resolve(payload.data)
    })
  })
}

/**
 * 验证结束后的硬核验：被测命令成功、零污染通过、租约端口全部关闭、
 * 本次租约释放、源码工作区与验证前一致。
 * 同机其他会话可能持有自己的租约，只提示不触碰，也不影响本次结论。
 */
export async function verifyManagedFinish({ repoRoot, before, summary, label }) {
  assert.equal(summary.commandExit, 0, '被测命令应以 0 退出')
  assert.equal(summary.protectClean, true, 'eucli-inst 零污染保护必须通过')
  process.stdout.write(`[${label}] 租约 ${summary.leaseId}（实例 ${summary.instance}）已收尾\n`)

  for (const [name, port] of Object.entries(summary.ports || {})) {
    await waitForPortClosed(port, { timeoutMs: 15_000, label: `租约端口 ${name}=${port}` })
  }
  await waitForLeaseReleased(summary.leaseId)
  const foreign = activeLeases().filter(item => item.leaseId !== summary.leaseId)
  if (foreign.length > 0) {
    const names = foreign.map(item => `${item.leaseId}(${item.name || item.app})`).join('、')
    process.stdout.write(`[${label}] 检测到 ${foreign.length} 个其他会话的并发租约：${names}；不属于本次验证，未触碰\n`)
  }

  // 租约目录可能已被回收，但残留进程的可执行文件路径仍带着租约 ID。
  const leaseTag = String(summary.leaseId || '').toLowerCase()
  if (leaseTag) {
    const leftovers = listProcesses().filter(entry => entry.path.toLowerCase().includes(leaseTag))
    assert.deepEqual(
      leftovers.map(entry => `${entry.pid}:${entry.path}`),
      [],
      '租约进程树必须退净',
    )
  }
  assertGitUnchanged(before, gitStatus(repoRoot), '源码工作区')
}

/** 原子入口共用：先拍 Git 快照，构建，再跑托管验证，最后统一收口。 */
export async function executeManagedAtom({ repoRoot, manifest, vars = {}, command, timeoutMs, label, build }) {
  const before = gitStatus(repoRoot)
  await build()
  process.stdout.write(`[${label}] 申请租约并执行托管验证 ...\n`)
  const summary = await runManagedProcess({ repoRoot, manifest, vars, command, timeoutMs })
  await verifyManagedFinish({ repoRoot, before, summary, label })
  process.stdout.write(`[${label}] 证据目录：${summary.evidence}\n`)
  process.stdout.write(`[${label}] ALL PASS\n`)
  return summary
}
