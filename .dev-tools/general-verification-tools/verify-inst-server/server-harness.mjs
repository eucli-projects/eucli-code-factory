#!/usr/bin/env node
// verify-inst-server 的托管脚本，两种模式：
//   supervise  在 eucli-inst 租约内复制二进制、执行 setup、常驻 serve，就绪后打印 STACK_READY；
//   verify     作为 eucli-inst run 的被测命令，走完鉴权、CLI、工作流、GitView 与进程树收尾。
//
// 该进程由 eucli-inst 的 Job Object 托管，租约结束时整棵树由内核终止；
// verify 仍会先主动结束 eucli-cfd 并核验端口关闭与进程退净。
import assert from 'node:assert/strict'
import fs from 'node:fs'
import net from 'node:net'
import path from 'node:path'
import process from 'node:process'

import {
  prepareIsolatedBinaries,
  readServiceProfile,
  startServerStack,
} from '../lib/cfd-stack.mjs'
import { API_VERSION, createApi, createCfCli, gitOutput, portMap } from '../lib/cf-client.mjs'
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
    cfd: bins.eucliCfd,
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
  // 常驻：Job Object 随租约关闭时由内核终止整棵树。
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
    cfd: path.join(binDir, `eucli-cfd${suffix}`),
    cf: path.join(binDir, `eucli-cf${suffix}`),
    testdata: path.join(binDir, `eucli-cf-testdata${suffix}`),
    gitview: path.join(binDir, `eucli-cfd-gitview${suffix}`),
    clientConfig: path.join(ctx.tempDir, 'client.toml'),
  }
  const { profile } = readServiceProfile(state.serverData)
  assert.equal(profile.port, ctx.apiPort)
  assert.match(profile.key, /^[0-9a-f]{64}$/)

  const base = `http://127.0.0.1:${ctx.apiPort}`
  const client = createApi({ base, key: profile.key })
  const cli = createCfCli({ cf: paths.cf, configPath: paths.clientConfig, cwd: repoRoot })
  const reporter = new Reporter('verify-inst-server', { evidenceDir: ctx.evidenceDir })
  let finished = false

  try {
    await cli.configure(base, profile.key)

    const fixtureRoot = path.join(ctx.tempDir, 'fixture')
    const spacesRoot = path.join(ctx.tempDir, 'spaces')
    fs.mkdirSync(spacesRoot, { recursive: true })

    let registration
    let task
    const branchName = '001-hello/grpc'
    let worktree
    let currentPorts
    let pr
    let syncedCommit

    await reporter.step('1/6 冷启动画像与鉴权门禁', async () => {
      const noKey = await createApi({ base, key: '' })(`/v1/spaces`)
      assert.equal(noKey.status, 401)
      assert.equal(noKey.text.includes(profile.key), false, '401 响应不得泄露明文 Key')

      const wrongKey = await createApi({ base, key: 'f'.repeat(64) })(`/v1/spaces`)
      assert.equal(wrongKey.status, 401)
      assert.equal(wrongKey.text.includes(profile.key), false)

      const wrongVersion = await createApi({ base, key: profile.key, version: '0' })(`/v1/spaces`)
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

    await reporter.step('2/6 测试数据、开发空间与任务', async () => {
      const fixture = await runProcess(
        paths.testdata,
        ['build', '-out', fixtureRoot, '-scenario', 'adapter', '-branches', '1'],
        { cwd: repoRoot, env: sanitizedEnv(), label: 'eucli-cf-testdata build', timeoutMs: 120_000 },
      )
      const fixtureInfo = JSON.parse(fixture.stdout)
      assert.equal(fixtureInfo.scenario, 'adapter')
      assert.equal(fs.existsSync(fixtureInfo.repo), true)

      registration = await cli.json(['init', fixtureInfo.repo], { cwd: spacesRoot })
      assert.match(registration.id, /^[0-9a-z-]+$/)
      assert.equal(fs.existsSync(registration.root), true)
      // 本机全局 core.autocrlf=true 会让 testdata 的 autocrlf=false 比对误判整棵树；
      // 开发空间仓库固定关闭转换，后续开出的工作树与索引保持同一套 LF。
      await gitOutput(
        ['-C', path.join(registration.root, path.basename(fixtureInfo.repo)), 'config', 'core.autocrlf', 'false'],
        { cwd: repoRoot },
      )

      const status = await cli.json(['status', '--space', registration.id])
      assert.equal(status.mainBranch, 'main')
      assert.equal(status.mainCommit, fixtureInfo.head)
      assert.deepEqual(status.branches, [])
      assert.deepEqual(status.problems, [])

      const ping = await cli.json(['ping'])
      assert.equal(ping.status, 'ok')
      assert.equal(ping.info.apiVersion, API_VERSION)

      task = await cli.json(['task', 'new', 'hello', '--space', registration.id])
      assert.equal(task.number, 1)
      assert.equal(task.name, '001-hello')
      assert.equal(task.status, 'active')
      assert.equal(fs.existsSync(task.path), true)

      const taskList = await cli.json(['task', 'list', '--status', 'active', '--space', registration.id])
      assert.equal(taskList.tasks.some(item => item.name === '001-hello'), true)
      reporter.fact('space', { id: registration.id, root: registration.root, task: task.name, fixture: fixtureInfo.head })
    })

    await reporter.step('3/6 分支、端口刷新与适配器改写', async () => {
      const opened = await cli.json(['branch', 'new', branchName, '--space', registration.id])
      assert.equal(opened.branch, branchName)
      assert.equal(opened.instance, '001-grpc')
      const status = await cli.json(['status', '--space', registration.id])
      assert.equal(opened.commit, status.mainCommit)
      worktree = opened.worktree
      assert.equal(fs.existsSync(worktree), true)
      currentPorts = portMap(opened.ports)
      assert.deepEqual(Object.keys(currentPorts), ['web'], '测试数据的适配器只声明 web 端口')
      assert.equal(typeof currentPorts.web, 'number')
      assert.deepEqual(opened.files.sort(), ['.env.local', 'app.conf'])

      assert.match(fs.readFileSync(path.join(worktree, '.env.local'), 'utf8'), /APP_ID=miniapp-001-grpc/)
      assert.match(fs.readFileSync(path.join(worktree, '.env.local'), 'utf8'), /BRANCH=001-hello\/grpc/)
      assert.match(fs.readFileSync(path.join(worktree, '.env.local'), 'utf8'), new RegExp(`WEB_PORT=${currentPorts.web}`))
      assert.match(fs.readFileSync(path.join(worktree, 'app.conf'), 'utf8'), new RegExp(`listen = ${currentPorts.web}`))

      // 占住 web 端口，让刷新必须换掉它。
      const blocker = net.createServer()
      await new Promise((resolve, reject) => {
        blocker.once('error', reject)
        blocker.listen(currentPorts.web, '127.0.0.1', resolve)
      })
      try {
        const refreshed = await cli.json(['ports', 'refresh', branchName, '--space', registration.id])
        const refreshedPorts = portMap(refreshed.ports)
        assert.notEqual(refreshedPorts.web, currentPorts.web, '被占用的 web 端口必须被换掉')
        const change = refreshed.changes.find(item => item.name === 'web')
        assert.equal(change?.old, currentPorts.web)
        assert.equal(change?.new, refreshedPorts.web)
        assert.match(fs.readFileSync(path.join(worktree, '.env.local'), 'utf8'), new RegExp(`WEB_PORT=${refreshedPorts.web}`))
        assert.match(fs.readFileSync(path.join(worktree, 'app.conf'), 'utf8'), new RegExp(`listen = ${refreshedPorts.web}`))
        currentPorts = refreshedPorts
      } finally {
        await new Promise(resolve => blocker.close(resolve))
      }
      reporter.fact('branch', { name: branchName, instance: opened.instance, worktree, ports: currentPorts })
    })

    await reporter.step('4/6 PR、反馈与指南闭环', async () => {
      fs.writeFileSync(path.join(worktree, 'app', 'feature.txt'), '验证 PR 的第一次改动\n')
      // 连同适配器按刷新后端口改写的 app.conf 一起提交，保持工作区干净。
      await gitOutput(['-C', worktree, 'add', '--', 'app/feature.txt', 'app.conf'], { cwd: repoRoot })
      await gitOutput(
        ['-C', worktree, '-c', 'user.name=验证', '-c', 'user.email=verify@example.com', 'commit', '-q', '-m', '第一次改动'],
        { cwd: repoRoot },
      )
      const firstCommit = await gitOutput(['-C', worktree, 'rev-parse', 'HEAD'], { cwd: repoRoot })

      pr = await cli.json(['pr', 'create', '--title', '验证 PR', '--desc', '## 验证\n\n- 第一次改动', branchName, '--space', registration.id])
      assert.equal(pr.id, 'pr-001')
      assert.equal(pr.status, 'open')
      assert.equal(pr.commit, firstCommit)
      assert.equal(pr.headMatchesPR, true)

      fs.writeFileSync(path.join(worktree, 'app', 'feature.txt'), '验证 PR 的第二次改动\n')
      await gitOutput(['-C', worktree, 'add', '--', 'app/feature.txt'], { cwd: repoRoot })
      await gitOutput(
        ['-C', worktree, '-c', 'user.name=验证', '-c', 'user.email=verify@example.com', 'commit', '-q', '-m', '第二次改动'],
        { cwd: repoRoot },
      )
      const secondCommit = await gitOutput(['-C', worktree, 'rev-parse', 'HEAD'], { cwd: repoRoot })

      const synced = await cli.json(['pr', 'update', pr.id, '--sync', '--space', registration.id])
      assert.equal(synced.commit, secondCommit)
      assert.equal(synced.headMatchesPR, true)
      syncedCommit = synced.commit

      const merged = await cli.json(['pr', 'merge', pr.id, '--note', '验证合并', '--space', registration.id])
      assert.equal(merged.status, 'merged')
      assert.equal(merged.note, '验证合并')

      const feedback = await cli.json([
        'feedback', 'add',
        '--kind', 'pain',
        '--title', '验证反馈',
        '--detail', '验证反馈闭环',
        '--space', registration.id,
        '--branch', branchName,
      ])
      assert.match(feedback.id, /^fb-/)
      assert.equal(feedback.kind, 'pain')
      assert.equal(feedback.status, 'open')
      assert.equal(feedback.spaceId, registration.id)
      assert.equal(feedback.branch, branchName)

      const openList = await cli.json(['feedback', 'list', '--status', 'open'])
      assert.equal(openList.items.some(item => item.id === feedback.id), true)

      const resolved = await cli.json(['feedback', 'resolve', feedback.id, '--note', '已验证'])
      assert.equal(resolved.status, 'resolved')
      const resolvedList = await cli.json(['feedback', 'list', '--status', 'resolved'])
      assert.equal(resolvedList.items.some(item => item.id === feedback.id && item.status === 'resolved'), true)

      const guideJson = await cli.json(['guide', 'usage', '--json'])
      assert.equal(guideJson.name, 'usage')
      assert.ok(String(guideJson.content || '').length > 200)
      const guideRaw = await cli.run(['guide', 'usage'])
      assert.match(guideRaw.stdout, /^#/m, 'guide 默认应输出原始 Markdown')

      reporter.fact('pr', { id: pr.id, firstCommit, syncedCommit, status: merged.status })
      reporter.fact('feedback', { id: feedback.id, status: resolved.status })
    })

    await reporter.step('5/6 GitView 实机与越权拒绝', async () => {
      const beforeDirty = await gitOutput(['-C', worktree, 'status', '--porcelain=v1', '-uall'], { cwd: repoRoot })
      assert.equal(beforeDirty, '', '跑 dirty 前工作树必须干净')
      const dirty = await runProcess(paths.testdata, ['dirty', '-worktree', worktree], {
        cwd: repoRoot,
        env: sanitizedEnv(),
        label: 'eucli-cf-testdata dirty',
        timeoutMs: 120_000,
        allowFailure: true,
      })
      if (dirty.code !== 0) {
        throw new Error(`eucli-cf-testdata dirty 失败（退出码 ${dirty.code}）\n${dirty.stdout}`)
      }

      // dirty 会先补一个基线提交，当前 HEAD 以工作树为准。
      const currentHead = await gitOutput(['-C', worktree, 'rev-parse', 'HEAD'], { cwd: repoRoot })
      assert.notEqual(currentHead, syncedCommit)

      const targets = await client(`/v1/spaces/${registration.id}/gitview/targets`)
      assert.equal(targets.status, 200)
      assert.equal(targets.json.targets.length, 2)
      assert.equal(targets.json.targets[0].main, true)
      assert.equal(targets.json.targets[0].name, 'main')
      const branchTarget = targets.json.targets.find(item => item.name === branchName)
      assert.equal(Boolean(branchTarget), true)
      assert.equal(branchTarget.head, currentHead)

      const log = await client(`/v1/spaces/${registration.id}/gitview/log?target=${encodeURIComponent(branchName)}&limit=20`)
      assert.equal(log.status, 200)
      assert.ok(log.json.commits.length >= 1)
      assert.equal(log.json.commits[0].id, currentHead)

      const status = await client(`/v1/spaces/${registration.id}/gitview/status?target=${encodeURIComponent(branchName)}`)
      assert.equal(status.status, 200)
      assert.ok(status.json.staged.length > 0, '应能看到已暂存改动')
      assert.ok(status.json.unstaged.length > 0, '应能看到未暂存改动')

      const detail = await client(`/v1/spaces/${registration.id}/gitview/commits/${currentHead}`)
      assert.equal(detail.status, 200)
      assert.ok(detail.json.files.length > 0)

      const pair = await client(
        `/v1/spaces/${registration.id}/gitview/file?side=unstaged&target=${encodeURIComponent(branchName)}&path=${encodeURIComponent('dirty/modify-unstaged.txt')}`,
      )
      assert.equal(pair.status, 200)
      assert.equal(pair.json.before.kind, 'text')
      assert.equal(pair.json.after.kind, 'text')
      assert.notEqual(pair.json.before.text, pair.json.after.text)

      const traversal = await client(
        `/v1/spaces/${registration.id}/gitview/file?side=unstaged&target=${encodeURIComponent(branchName)}&path=${encodeURIComponent('../etc/passwd')}`,
      )
      assert.ok(traversal.status >= 400, `越界路径必须被拒绝，实际 ${traversal.status}`)
      assert.ok(traversal.json?.error, '拒绝时必须给出错误原因')

      const ghost = await client(`/v1/spaces/${registration.id}/gitview/status?target=${encodeURIComponent('999-ghost/ghost')}`)
      assert.ok(ghost.status >= 400, `未登记目标必须被拒绝，实际 ${ghost.status}`)

      const unauthorized = await createApi({ base, key: 'f'.repeat(64) })(`/v1/spaces/${registration.id}/gitview/targets`)
      assert.equal(unauthorized.status, 401)

      const gitviewProcesses = processTree(state.serverPid).filter(entry =>
        /eucli-cfd-gitview/.test(entry.path || entry.name || ''),
      )
      assert.ok(gitviewProcesses.length >= 1, 'GitView 子进程应作为 eucli-cfd 的后代运行')
      const binPrefix = binDir.toLowerCase()
      assert.equal(
        gitviewProcesses.every(entry => entry.path.toLowerCase().startsWith(binPrefix)),
        true,
        'GitView 必须来自租约内的隔离副本',
      )

      reporter.fact('gitview', {
        targets: targets.json.targets.map(item => item.name),
        staged: status.json.staged.length,
        unstaged: status.json.unstaged.length,
        gitviewPids: gitviewProcesses.map(item => item.pid),
        rejected: { traversal: traversal.status, ghost: ghost.status, unauthorized: unauthorized.status },
      })
    })

    await reporter.step('6/6 退役、归档与进程树收尾', async () => {
      const retired = await cli.json(['branch', 'retire', branchName, '--space', registration.id])
      assert.equal(retired.branch, branchName)
      assert.deepEqual(portMap(retired.releasedPorts), currentPorts)
      assert.equal(fs.existsSync(worktree), false, '退役后工作树必须被删除')
      const statusAfter = await cli.json(['status', '--space', registration.id])
      assert.deepEqual(statusAfter.branches, [])

      const archived = await cli.json(['task', 'archive', '001-hello', '--space', registration.id])
      assert.equal(archived.status, 'archived')
      assert.equal(fs.existsSync(archived.path), true)
      const activeTasks = await cli.json(['task', 'list', '--status', 'active', '--space', registration.id])
      assert.deepEqual(activeTasks.tasks, [])
      const archivedTasks = await cli.json(['task', 'list', '--status', 'archived', '--space', registration.id])
      assert.equal(archivedTasks.tasks.some(item => item.name === '001-hello'), true)

      const beforePids = processTree(state.serverPid).map(item => item.pid)
      assert.ok(beforePids.includes(state.serverPid))
      terminateProcessTree(state.serverPid)
      await waitForPortClosed(ctx.apiPort, { timeoutMs: 15_000, label: 'eucli-cfd API 端口' })
      await waitForPidsGone(beforePids, { timeoutMs: 15_000, label: 'eucli-cfd / eucli-cfd-gitview 进程树' })

      const binPrefix = binDir.toLowerCase()
      const leftovers = listProcesses().filter(entry => entry.path.toLowerCase().startsWith(binPrefix))
      assert.deepEqual(leftovers.map(entry => `${entry.pid}:${entry.path}`), [], '租约 bin 目录不应残留进程')
      assert.equal(await isPortOpen(ctx.apiPort), false)

      reporter.fact('cleanup', { killed: beforePids, portClosed: ctx.apiPort, worktreeRemoved: true })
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
