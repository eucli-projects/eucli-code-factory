// 打包编排：开 000-ephemeral/pkg-* 临时分支，在临时分支自己的运行区里调用 package.mjs 做正式打包；
// 失败立即退役临时分支，成功暂不退役，等上层 fw-release-protocol 结束后用 package-cleanup 统一退役。
//
// 本脚本可能从仓库根目录或 eucli-cf-console/ 子目录被 eucli-run 调用，因此基于自身位置定位仓库根，
// 并始终在仓库根执行 eucli-cf（由它按当前目录自动识别开发空间，不硬编码任何绝对路径）。
import { spawn } from 'node:child_process'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(__dirname, '..', '..', '..')
const PACKAGE_SCRIPT = '.dev-tools/build/cf-adapter/package.mjs'
const EPHEMERAL_PREFIX = '000-ephemeral/pkg-'
const MODE_BY_SUBCOMMAND = {
  'package-server': 'server',
  'package-console': 'console',
}

function log(message) {
  process.stderr.write(`[run-ephemeral] ${message}\n`)
}

function fail(message) {
  throw new Error(message)
}

function cmdQuote(value) {
  const raw = String(value)
  if (!raw) return '""'
  if (!/[\s"^&|<>%]/.test(raw)) return raw
  return `"${raw.replaceAll('%', '%%').replace(/["^]/g, match => `^${match}`)}"`
}

// Windows 上 eucli-cf 是 .cmd 垫片，经 cmd.exe /d /s /c 调用，避免 spawn ENOENT。
function spawnCf(args, cwd = repoRoot) {
  const spec = process.platform === 'win32'
    ? {
        command: process.env.ComSpec || 'cmd.exe',
        args: ['/d', '/s', '/c', ['eucli-cf', ...args].map(cmdQuote).join(' ')],
      }
    : { command: 'eucli-cf', args }
  log(`> eucli-cf ${args.join(' ')}`)
  return new Promise((resolve, reject) => {
    const child = spawn(spec.command, spec.args, {
      cwd,
      stdio: ['ignore', 'pipe', 'inherit'],
      windowsHide: true,
      shell: false,
    })
    let stdout = ''
    child.stdout.setEncoding('utf8')
    child.stdout.on('data', chunk => { stdout += chunk })
    child.on('error', reject)
    child.on('close', code => resolve({ code: code ?? -1, stdout }))
  })
}

function parseJsonOutput(stdout, label) {
  const trimmed = String(stdout || '').trim()
  if (!trimmed) fail(`${label} 没有输出 JSON`)
  try {
    return JSON.parse(trimmed)
  } catch (error) {
    fail(`${label} 的输出不是合法 JSON：${error.message}`)
  }
}

function isTerminal(job) {
  return job.state === 'succeeded' || job.state === 'failed'
}

// 单次 wait 最多 300 秒；未到终态时继续等待。
async function waitJob(jobId) {
  for (;;) {
    const out = await spawnCf(['wait', jobId, '--timeout', '300'])
    const job = parseJsonOutput(out.stdout, `eucli-cf wait ${jobId}`)
    if (isTerminal(job)) return job
    log(`作业 ${jobId} 仍在 ${job.state}，继续等待`)
  }
}

async function submitJob(args, label) {
  const out = await spawnCf(args)
  if (out.code !== 0) fail(`${label} 失败（退出码 ${out.code}）`)
  const job = parseJsonOutput(out.stdout, label)
  if (!job.id) fail(`${label} 没有返回作业号`)
  return job.id
}

async function retireBranch(branch) {
  const jobId = await submitJob(['branch', 'retire', branch], `branch retire ${branch}`)
  const job = await waitJob(jobId)
  if (job.state !== 'succeeded') fail(`退役临时分支 ${branch} 失败：${job.reason || job.state}`)
  log(`已退役临时分支 ${branch}`)
}

async function listEphemeralBranches() {
  const out = await spawnCf(['status'])
  if (out.code !== 0) fail(`eucli-cf status 失败（退出码 ${out.code}）`)
  const status = parseJsonOutput(out.stdout, 'eucli-cf status')
  const branches = Array.isArray(status.branches) ? status.branches : []
  return branches
    .map(entry => String(entry?.name || ''))
    .filter(name => name.startsWith(EPHEMERAL_PREFIX))
}

function newBranchName() {
  return `${EPHEMERAL_PREFIX}${Date.now().toString(36)}-${process.pid}`
}

async function openEphemeralBranch() {
  const branch = newBranchName()
  const jobId = await submitJob(['branch', 'new', branch], `branch new ${branch}`)
  const job = await waitJob(jobId)
  if (job.state !== 'succeeded') fail(`开临时分支 ${branch} 失败：${job.reason || job.state}`)
  const worktree = String(job.result?.worktree || '').trim()
  if (!worktree) fail(`开临时分支 ${branch} 的作业没有返回工作树路径`)
  log(`临时分支 ${branch} 就绪：${worktree}`)
  return { branch, worktree }
}

async function packageViaEphemeral(subcommand) {
  const mode = MODE_BY_SUBCOMMAND[subcommand]
  if (!mode) fail(`未知子命令 ${subcommand}`)
  const { branch, worktree } = await openEphemeralBranch()
  let result
  try {
    const out = await spawnCf(['exec', '--branch', branch, '--', 'node', PACKAGE_SCRIPT, mode], worktree)
    if (out.code !== 0) fail(`临时分支内打包失败（退出码 ${out.code}）`)
    result = parseJsonOutput(out.stdout, 'package.mjs')
  } catch (error) {
    try {
      await retireBranch(branch)
    } catch (retireError) {
      fail(`${error.message}\n且退役临时分支失败：${retireError.message}`)
    }
    throw error
  }
  process.stdout.write(`${JSON.stringify({ ...result, branch })}\n`)
}

async function packageCleanup(args) {
  const positional = args.filter(arg => arg !== '--')
  if (positional.length > 1) fail(`package-cleanup 最多接受一个分支名：${positional.join(' ')}`)
  const targets = positional.length > 0 ? positional : await listEphemeralBranches()
  for (const branch of targets) {
    if (!branch.startsWith(EPHEMERAL_PREFIX)) {
      fail(`package-cleanup 只允许退役 ${EPHEMERAL_PREFIX}* 临时分支：${branch}`)
    }
    await retireBranch(branch)
  }
  process.stdout.write(`${JSON.stringify({ status: 'ok', retired: targets })}\n`)
}

async function main() {
  const [subcommand, ...rest] = process.argv.slice(2)
  if (subcommand === 'package-cleanup') {
    await packageCleanup(rest)
    return
  }
  if (subcommand in MODE_BY_SUBCOMMAND) {
    await packageViaEphemeral(subcommand)
    return
  }
  fail('用法：node .dev-tools/build/cf-adapter/run-ephemeral.mjs <package-server|package-console|package-cleanup [分支]>')
}

await main().catch(error => {
  log(`失败：${error instanceof Error ? error.message : String(error)}`)
  process.exitCode = 1
})
