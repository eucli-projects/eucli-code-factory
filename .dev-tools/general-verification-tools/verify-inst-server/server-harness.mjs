#!/usr/bin/env node
// verify-inst-server 的托管脚本，两种模式：
//   supervise  在 eucli-inst 租约内复制二进制、执行 setup、常驻 serve，就绪后打印 STACK_READY；
//   verify     作为 eucli-inst run 的被测命令，走完鉴权、双形态登记、只读 CLI/GitView 与进程树收尾。
//
// 该进程由 eucli-inst 的 Job Object 托管，租约结束时整棵树由内核终止；
// verify 仍会先主动结束 eucli-rdd 并核验端口关闭与进程退净。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'

import {
  prepareIsolatedBinaries,
  readServiceProfile,
  startServerStack,
} from '../lib/rdd-stack.mjs'
import { API_VERSION, createApi, createRdCli, gitOutput } from '../lib/rd-client.mjs'
import {
  assertRepoRoot,
  readJsonIfExists,
  Reporter,
  repoRootFrom,
  runProcess,
  sanitizedEnv,
  setExitCodeFrom,
  writeJsonEvidence,
} from '../lib/runtime.mjs'
import {
  isPortOpen,
  listProcesses,
  processTree,
  terminateProcessTree,
  waitForPidsGone,
  waitForPortClosed,
} from '../lib/process-probe.mjs'

const repoRoot = assertRepoRoot(repoRootFrom(import.meta.url))
const STACK_STATE = 'stack-state.json'

const requiredEnv = name => {
  const value = String(process.env[name] || '').trim()
  if (!value) throw new Error(`缺少环境变量 ${name}：必须由 eucli-inst 租约注入`)
  return value
}

function leaseContext() {
  return {
    apiPort: Number(requiredEnv('EUCLI_INST_PORT_API')),
    dataDir: requiredEnv('EUCLI_INST_DATA_DIR'),
    tempDir: requiredEnv('EUCLI_INST_TEMP_DIR'),
    logsDir: requiredEnv('EUCLI_INST_LOGS_DIR'),
    evidenceDir: process.env.EUCLI_INST_EVIDENCE_DIR || '',
    stateFile: path.join(requiredEnv('EUCLI_INST_TEMP_DIR'), STACK_STATE),
  }
}

// ---------------------------------------------------------------------------
// supervise
// ---------------------------------------------------------------------------

async function supervise() {
  const ctx = leaseContext()
  const serverData = path.join(ctx.dataDir, 'server')
  const bins = prepareIsolatedBinaries({
    tempDir: ctx.tempDir,
    sourceDir: process.env.EUCLI_VERIFY_BIN_DIR,
  })
  const stack = await startServerStack({
    cfd: bins.eucliRdd,
    serverData,
    apiPort: ctx.apiPort,
    logsDir: ctx.logsDir,
    repoRoot,
  })

  writeJsonEvidence(ctx.tempDir, STACK_STATE, {
    serverData,
    apiPort: ctx.apiPort,
    serverPid: stack.child.pid,
    gitview: bins.gitview,
  })

  const shutdown = () => {
    void stack.stop().finally(() => process.exit(0))
  }
  process.on('SIGTERM', shutdown)
  process.on('SIGINT', shutdown)

  process.stdout.write(`STACK_READY api=${ctx.apiPort}\n`)
  setInterval(() => {}, 1 << 30)
}

// ---------------------------------------------------------------------------
// verify
// ---------------------------------------------------------------------------

async function verify() {
  const ctx = leaseContext()
  const state = readJsonIfExists(ctx.stateFile)
  if (!state) throw new Error(`缺少托管状态文件：${ctx.stateFile}`)
  const binDir = path.join(ctx.tempDir, 'bin')
  const suffix = process.platform === 'win32' ? '.exe' : ''
  const paths = {
    binDir,
    cfd: path.join(binDir, `eucli-rdd${suffix}`),
    cf: path.join(binDir, `eucli-rd${suffix}`),
    testdata: path.join(binDir, `eucli-rd-testdata${suffix}`),
    gitview: path.join(binDir, `eucli-rdd-gitview${suffix}`),
    clientConfig: path.join(ctx.tempDir, 'client.toml'),
  }
  const { profile } = readServiceProfile(state.serverData)
  assert.equal(profile.port, ctx.apiPort)
  assert.match(profile.key, /^[0-9a-f]{64}$/)

  const base = `http://127.0.0.1:${ctx.apiPort}`
  const client = createApi({ base, key: profile.key })
  const cli = createRdCli({ cf: paths.cf, configPath: paths.clientConfig, cwd: repoRoot })
  const reporter = new Reporter('verify-inst-server', { evidenceDir: ctx.evidenceDir })
  let finished = false

  try {
    await cli.configure(base, profile.key)

    const fixtureRoot = path.join(ctx.tempDir, 'fixture')
    const spacesRoot = path.join(ctx.tempDir, 'spaces')
    fs.mkdirSync(spacesRoot, { recursive: true })

    let devSpaceReg
    let ordinaryReg
    const branchName = 'feat/grpc'
    const uncheckedBranch = 'archive/only-ref'
    let worktree

    await reporter.step('1/5 冷启动画像与鉴权门禁', async () => {
      const noKey = await createApi({ base, key: '' })('/v1/spaces')
      assert.equal(noKey.status, 401)
      assert.equal(noKey.text.includes(profile.key), false, '401 响应不得泄露明文 Key')

      const wrongKey = await createApi({ base, key: 'f'.repeat(64) })('/v1/spaces')
      assert.equal(wrongKey.status, 401)
      assert.equal(wrongKey.text.includes(profile.key), false)

      const wrongVersion = await createApi({ base, key: profile.key, version: '0' })('/v1/spaces')
      assert.equal(wrongVersion.status, 400)

      const setupAgain = await runProcess(
        paths.cfd,
        ['setup', '--data', state.serverData, '--listen', `127.0.0.1:${ctx.apiPort}`],
        { cwd: repoRoot, env: sanitizedEnv(), allowFailure: true, label: '重复 setup' },
      )
      assert.notEqual(setupAgain.code, 0, '重复 setup 必须被拒绝')
      assert.match(setupAgain.stdout, /已.*初始化/, '重复 setup 应明确报告冲突')

      const after = readServiceProfile(state.serverData).profile
      assert.deepEqual(after, profile, '重复 setup 不得改写服务画像')
      reporter.fact('auth', { noKey: 401, wrongKey: 401, wrongVersion: 400, repeatSetup: setupAgain.code })
    })

    await reporter.step('2/5 双形态登记（零配置 dev-space 与普通 Git 仓库）', async () => {
      const fixture = await runProcess(
        paths.testdata,
        ['build', '-out', fixtureRoot, '-scenario', 'gitview', '-branches', '1'],
        { cwd: repoRoot, env: sanitizedEnv(), label: 'eucli-rd-testdata build', timeoutMs: 120_000 },
      )
      const fixtureInfo = JSON.parse(fixture.stdout)
      assert.equal(fs.existsSync(fixtureInfo.repo), true)

      // 构造包含 2 个独立子仓库（主项目 + 工作树，以及 docs 仓）的多仓库父目录
      const devSpaceDir = path.join(spacesRoot, 'demo-workspace')
      const mainRepoDir = path.join(devSpaceDir, 'demo')
      const docsRepoDir = path.join(devSpaceDir, 'docs')
      const worktreesDir = path.join(devSpaceDir, 'worktrees')
      fs.mkdirSync(worktreesDir, { recursive: true })
      await gitOutput(['clone', '-q', fixtureInfo.repo, mainRepoDir], { cwd: repoRoot })
      await gitOutput(['-C', mainRepoDir, 'config', 'core.autocrlf', 'false'], { cwd: repoRoot })
      worktree = path.join(worktreesDir, 'feat-grpc')
      await gitOutput(['-C', mainRepoDir, 'worktree', 'add', '-q', '-b', branchName, worktree, 'HEAD'], { cwd: repoRoot })
      await gitOutput(['-C', mainRepoDir, 'branch', uncheckedBranch, 'HEAD'], { cwd: repoRoot })
      await gitOutput(['clone', '-q', fixtureInfo.repo, docsRepoDir], { cwd: repoRoot })

      // 构造普通本地 Git 仓库
      const ordinaryDir = path.join(spacesRoot, 'plain-repo')
      await gitOutput(['clone', '-q', fixtureInfo.repo, ordinaryDir], { cwd: repoRoot })
      await gitOutput(['-C', ordinaryDir, 'branch', 'feat/plain-local', 'HEAD'], { cwd: repoRoot })

      devSpaceReg = await cli.json(['space', 'register', devSpaceDir])
      assert.equal(devSpaceReg.kind, 'multi-repo')
      assert.equal(devSpaceReg.repoCount, 2)

      // 同路径重复登记幂等
      const devSpaceRegAgain = await cli.json(['space', 'register', devSpaceDir])
      assert.equal(devSpaceRegAgain.id, devSpaceReg.id)

      ordinaryReg = await cli.json(['space', 'register', ordinaryDir])
      assert.equal(ordinaryReg.kind, 'repo')

      const list = await cli.json(['space', 'list'])
      assert.equal(list.length, 2)

      const devStatus = await cli.json(['status', '--space', devSpaceReg.id])
      assert.equal(devStatus.kind, 'multi-repo')
      assert.equal(devStatus.repos.length, 2)
      assert.equal(devStatus.mainBranch, 'main')
      assert.deepEqual(devStatus.problems, [])
      assert.ok(devStatus.targets.some(t => t.name === branchName && t.checkedOut))
      assert.ok(devStatus.targets.some(t => t.name === uncheckedBranch && !t.checkedOut))

      const repoStatus = await cli.json(['status', '--space', ordinaryReg.id])
      assert.equal(repoStatus.kind, 'repo')
      assert.ok(repoStatus.targets.some(t => t.name === 'feat/plain-local' && !t.checkedOut))

      const ping = await cli.json(['ping'])
      assert.equal(ping.status, 'ok')
      assert.equal(ping.info.apiVersion, API_VERSION)
      reporter.fact('spaces', { devSpace: devSpaceReg.id, ordinaryRepo: ordinaryReg.id })
    })

    await reporter.step('3/5 只读 CLI Git 查询（工作树与未检出分支）', async () => {
      fs.writeFileSync(path.join(worktree, 'feature.txt'), '只读验证提交\n', 'utf8')
      await gitOutput(['-C', worktree, 'add', '--', 'feature.txt'], { cwd: repoRoot })
      await gitOutput(
        ['-C', worktree, '-c', 'user.name=验证', '-c', 'user.email=verify@example.com', 'commit', '-q', '-m', '验证：新增特性文件'],
        { cwd: repoRoot },
      )
      const head = await gitOutput(['-C', worktree, 'rev-parse', 'HEAD'], { cwd: repoRoot })

      const targets = await cli.json(['git', 'targets', '--space', devSpaceReg.id])
      assert.ok(targets.targets.some(t => t.name === branchName && t.checkedOut && t.head === head))
      assert.ok(targets.targets.some(t => t.name === uncheckedBranch && !t.checkedOut))

      const branchLog = await cli.json(['git', 'log', '--target', branchName, '--limit', '5', '--space', devSpaceReg.id])
      assert.equal(branchLog.commits[0].id, head)

      const uncheckedLog = await cli.json(['git', 'log', '--target', uncheckedBranch, '--limit', '5', '--space', devSpaceReg.id])
      assert.ok(uncheckedLog.commits.length >= 1)

      const detail = await cli.json(['git', 'commit', head, '--space', devSpaceReg.id])
      assert.ok(detail.files.some(f => f.path === 'feature.txt'))

      const pair = await cli.json([
        'git', 'file', '--side', 'commit', '--target', branchName, '--commit', head, '--path', 'feature.txt', '--space', devSpaceReg.id,
      ])
      assert.equal(pair.after.kind, 'text')
      assert.match(pair.after.text, /只读验证提交/)
      reporter.fact('cliGit', { head, targetCount: targets.targets.length })
    })

    await reporter.step('4/5 GitView HTTP 实机、脏改动与越权拒绝', async () => {
      const dirty = await runProcess(paths.testdata, ['dirty', '-worktree', worktree], {
        cwd: repoRoot,
        env: sanitizedEnv(),
        label: 'eucli-rd-testdata dirty',
        timeoutMs: 120_000,
      })
      assert.equal(dirty.code, 0)
      const currentHead = await gitOutput(['-C', worktree, 'rev-parse', 'HEAD'], { cwd: repoRoot })

      const status = await client(`/v1/spaces/${devSpaceReg.id}/gitview/status?target=${encodeURIComponent(branchName)}`)
      assert.equal(status.status, 200)
      assert.ok(status.json.staged.length > 0, '应能看到已暂存改动')
      assert.ok(status.json.unstaged.length > 0, '应能看到未暂存改动')

      const pair = await client(
        `/v1/spaces/${devSpaceReg.id}/gitview/file?side=unstaged&target=${encodeURIComponent(branchName)}&path=${encodeURIComponent('dirty/modify-unstaged.txt')}`,
      )
      assert.equal(pair.status, 200)
      assert.equal(pair.json.before.kind, 'text')
      assert.equal(pair.json.after.kind, 'text')
      assert.notEqual(pair.json.before.text, pair.json.after.text)

      // 未检出分支不允许查工作区状态，但可以查历史与提交详情
      const uncheckedStatus = await client(
        `/v1/spaces/${devSpaceReg.id}/gitview/status?target=${encodeURIComponent(uncheckedBranch)}`,
      )
      assert.ok(uncheckedStatus.status >= 400, '未检出分支查询工作区状态必须被拒绝')

      const traversal = await client(
        `/v1/spaces/${devSpaceReg.id}/gitview/file?side=unstaged&target=${encodeURIComponent(branchName)}&path=${encodeURIComponent('../etc/passwd')}`,
      )
      assert.ok(traversal.status >= 400, `越界路径必须被拒绝，实际 ${traversal.status}`)

      const ghost = await client(`/v1/spaces/${devSpaceReg.id}/gitview/status?target=${encodeURIComponent('999-ghost/ghost')}`)
      assert.ok(ghost.status >= 400, `未登记目标必须被拒绝，实际 ${ghost.status}`)

      const unauthorized = await createApi({ base, key: 'f'.repeat(64) })(`/v1/spaces/${devSpaceReg.id}/gitview/targets`)
      assert.equal(unauthorized.status, 401)

      const gitviewProcesses = processTree(state.serverPid).filter(entry =>
        /eucli-rdd-gitview/.test(entry.path || entry.name || ''),
      )
      assert.ok(gitviewProcesses.length >= 1, 'GitView 子进程应作为 eucli-rdd 的后代运行')
      const binPrefix = binDir.toLowerCase()
      assert.equal(
        gitviewProcesses.every(entry => entry.path.toLowerCase().startsWith(binPrefix)),
        true,
        'GitView 必须来自租约内的隔离副本',
      )

      reporter.fact('gitview', {
        currentHead,
        staged: status.json.staged.length,
        unstaged: status.json.unstaged.length,
        gitviewPids: gitviewProcesses.map(item => item.pid),
        rejected: { traversal: traversal.status, ghost: ghost.status, uncheckedStatus: uncheckedStatus.status, unauthorized: unauthorized.status },
      })
    })

    await reporter.step('5/5 取消登记不删磁盘与进程树收尾', async () => {
      await cli.json(['space', 'unregister', '--space', ordinaryReg.id])
      assert.equal(fs.existsSync(ordinaryReg.root), true, '取消登记不得删除磁盘上的仓库目录')
      const remaining = await cli.json(['space', 'list'])
      assert.equal(remaining.length, 1)
      assert.equal(remaining[0].id, devSpaceReg.id)

      const beforePids = processTree(state.serverPid).map(item => item.pid)
      assert.ok(beforePids.includes(state.serverPid))
      terminateProcessTree(state.serverPid)
      await waitForPortClosed(ctx.apiPort, { timeoutMs: 15_000, label: 'eucli-rdd API 端口' })
      await waitForPidsGone(beforePids, { timeoutMs: 15_000, label: 'eucli-rdd / eucli-rdd-gitview 进程树' })

      const binPrefix = binDir.toLowerCase()
      const leftovers = listProcesses().filter(entry => entry.path.toLowerCase().startsWith(binPrefix))
      assert.deepEqual(leftovers.map(entry => `${entry.pid}:${entry.path}`), [], '租约 bin 目录不应残留进程')
      assert.equal(await isPortOpen(ctx.apiPort), false)

      reporter.fact('cleanup', { killed: beforePids, portClosed: ctx.apiPort })
    })

    finished = true
    const report = reporter.finish({ ok: true })
    assert.equal(report.ok, true)
    process.stdout.write(`\n[verify-inst-server] ALL PASS（${reporter.steps.filter(step => step.ok === true).length} 项）\n`)
  } finally {
    if (!finished) {
      try {
        terminateProcessTree(state.serverPid)
      } catch {
        /* 已经退出 */
      }
    }
  }
}

const mode = process.argv[2]
if (mode === 'supervise') {
  supervise().catch(error => {
    process.stderr.write(`[verify-inst-server] supervise 失败：${error.stack || error.message}\n`)
    process.exit(1)
  })
} else if (mode === 'verify') {
  verify().catch(error => {
    setExitCodeFrom(error)
  })
} else {
  process.stderr.write('用法：server-harness.mjs <supervise|verify>\n')
  process.exit(2)
}
