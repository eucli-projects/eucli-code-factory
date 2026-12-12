// server-state：用真实隔离 eucli-cfd 与 eucli-cf 建出可直接观察的完整开发空间。
// 空间、任务、分支、PR 与反馈全部走真实契约写盘，不手拼私有格式。
import fs from 'node:fs'
import path from 'node:path'

import { fromManifestPath, toManifestPath } from '../dataset.mjs'
import { commitFiles, disableAutocrlf, gitOutput, isWorktreeClean } from '../git.mjs'
import { connectCli, withServer } from '../server.mjs'

const SPACE_NAME = 'adapter-dev-space'

// 固定演示计划：每个任务一条分支；前三条各有一种状态的 PR，第四条留给脏改动。
const PLAN = [
  {
    slug: 'stream-api',
    topic: 'feature',
    dirtyTarget: false,
    commits: [
      {
        message: '演示：实现流式接口',
        files: {
          'app/stream.go': 'package main\n\n// Stream 是演示用的流式接口。\nfunc Stream() string {\n\treturn "stream"\n}\n',
          'app.conf': null, // 由适配器改写后一并提交
        },
      },
      {
        message: '演示：补充流式接口说明',
        files: {
          'docs/stream.md': '# 流式接口\n\n这一节由测试数据生成器写入，用于验证提交历史与文件详情。\n',
        },
      },
    ],
    pr: {
      status: 'open',
      title: '流式接口演示',
      description: '## 演示 PR\n\n- 新增 `Stream` 接口\n- 补充接口说明\n\n用于控制台 PR 看板观察。\n',
    },
  },
  {
    slug: 'console-ui',
    topic: 'layout',
    dirtyTarget: false,
    commits: [
      {
        message: '演示：调整控制台布局',
        files: {
          'app/layout.go': 'package main\n\n// Layout 是演示用的布局描述。\nfunc Layout() string {\n\treturn "layout"\n}\n',
          'app.conf': null,
        },
      },
    ],
    pr: {
      status: 'merged',
      title: '控制台布局调整',
      description: '## 已合并的演示 PR\n\n把侧栏与内容区重新排布，并记录一条合并备注。\n',
      note: '演示：验证合并状态流转',
    },
  },
  {
    slug: 'docs-guide',
    topic: 'content',
    dirtyTarget: false,
    commits: [
      {
        message: '演示：扩充指南内容',
        files: {
          'docs/guide.md': '# 演示指南\n\n## 第一节\n\n用于观察提交详情中的多行内容。\n',
          'app.conf': null,
        },
      },
    ],
    pr: {
      status: 'closed',
      title: '指南内容扩充',
      description: '## 已关闭的演示 PR\n\n这次改动被放弃，保留在 PR 看板中展示关闭状态。\n',
      note: '演示：验证关闭状态流转',
    },
  },
  {
    slug: 'sandbox',
    topic: 'scratch',
    dirtyTarget: true,
    commits: [
      {
        message: '演示：沙箱分支的起步提交',
        files: {
          'sandbox/notes.md': '# 沙箱分支\n\n这条分支专门承载未提交改动，不关联 PR。\n',
          'app.conf': null,
        },
      },
    ],
    pr: null,
  },
]

const FEEDBACK = [
  {
    kind: 'pain',
    title: '演示：反馈打开状态',
    detail: '生成器写入的第一条体系反馈，保持待处理状态。',
    status: 'open',
    branch: '001-stream-api/feature',
  },
  {
    kind: 'idea',
    title: '演示：反馈已处理状态',
    detail: '生成器写入的第二条体系反馈，验证 resolve 流程。',
    status: 'resolved',
    note: '演示：已处理',
  },
  {
    kind: 'bug',
    title: '演示：反馈已驳回状态',
    detail: '生成器写入的第三条体系反馈，验证 dismiss 流程。',
    status: 'dismissed',
    note: '演示：暂不采纳',
  },
]

function appConfOf(worktree) {
  const file = path.join(worktree, 'app.conf')
  return fs.readFileSync(file, 'utf8')
}

export async function runServerStateTopic(ctx) {
  const upstream = ctx.marker.upstreams.adapter
  if (!upstream) throw new Error('server-state 依赖 adapter 上游仓库，但摘要里没有它')
  const serverData = fromManifestPath(ctx.out, 'server')
  if (!fs.existsSync(path.join(serverData, 'server.toml'))) {
    throw new Error(`server-state 需要基底服务数据目录，但 ${serverData} 尚未初始化`)
  }
  const spacesParent = path.join(ctx.out, 'spaces')
  const spaceRoot = path.join(spacesParent, SPACE_NAME)
  if (fs.existsSync(spaceRoot)) {
    throw new Error(`开发空间 ${spaceRoot} 已存在；如果是上次中断的产物，请用 --reset 重建数据集`)
  }
  fs.mkdirSync(spacesParent, { recursive: true })

  const tasks = []
  const branches = []
  const prs = []
  const feedbacks = []
  let registration
  let spaceId
  let sourceRepo

  await withServer(
    {
      bins: ctx.bins,
      repoRoot: ctx.repoRoot,
      serverData,
      logsDir: ctx.logDir,
      label: 'server-state',
    },
    async ({ base, profile }) => {
      const { cli } = await connectCli({
        bins: ctx.bins,
        repoRoot: ctx.repoRoot,
        workDir: path.join(ctx.workDir, 'server-state-client'),
        base,
        key: profile.key,
      })

      registration = await cli.json(['init', fromManifestPath(ctx.out, upstream.repo)], { cwd: spacesParent })
      spaceId = registration.id
      const root = registration.root
      sourceRepo = path.join(root, path.basename(fromManifestPath(ctx.out, upstream.repo)))
      // 本机全局 core.autocrlf=true 会让 testdata 的 dirty 自核误判整棵树；
      // 开发空间仓库固定关闭转换，后续工作树与索引保持同一套 LF。
      await disableAutocrlf(sourceRepo)

      for (const entry of PLAN) {
        const task = await cli.json(['task', 'new', entry.slug, '--space', spaceId])
        tasks.push({ name: task.name, status: task.status })

        const branchName = `${task.name}/${entry.topic}`
        const opened = await cli.json(['branch', 'new', branchName, '--space', spaceId])
        const worktree = opened.worktree

        const commitRecords = []
        for (const commit of entry.commits) {
          const files = {}
          for (const [rel, content] of Object.entries(commit.files)) {
            files[rel] = content === null ? appConfOf(worktree) : content
          }
          await commitFiles({ worktree, files, message: commit.message })
          commitRecords.push({
            message: commit.message,
            files: Object.keys(files).map(file => ({ path: file, content: files[file] })),
          })
        }
        if (!(await isWorktreeClean(worktree))) {
          throw new Error(`分支 ${branchName} 提交后工作树仍不干净；适配器改写未被完整提交`)
        }

        const head = await gitOutput(['rev-parse', 'HEAD'], { cwd: worktree })
        branches.push({
          name: branchName,
          instance: opened.instance,
          worktree: toManifestPath(ctx.out, worktree),
          commit: head,
          files: opened.files,
          ports: opened.ports,
          commits: commitRecords,
          dirtyTarget: entry.dirtyTarget,
        })

        if (entry.pr) {
          const created = await cli.json([
            'pr', 'create',
            '--title', entry.pr.title,
            '--desc', entry.pr.description,
            branchName,
            '--space', spaceId,
          ])
          let final = created
          if (entry.pr.status === 'merged') {
            final = await cli.json(['pr', 'merge', created.id, '--note', entry.pr.note, '--space', spaceId])
          } else if (entry.pr.status === 'closed') {
            final = await cli.json(['pr', 'close', created.id, '--note', entry.pr.note, '--space', spaceId])
          }
          if (final.status !== entry.pr.status) {
            throw new Error(`PR ${created.id} 状态流转失败：期望 ${entry.pr.status}，实际 ${final.status}`)
          }
          prs.push({
            id: final.id,
            branch: branchName,
            commit: final.commit,
            status: final.status,
            title: final.title,
          })
        }
      }

      for (const item of FEEDBACK) {
        const args = [
          'feedback', 'add',
          '--kind', item.kind,
          '--title', item.title,
          '--detail', item.detail,
          '--space', spaceId,
        ]
        const branchName = item.branch || null
        if (branchName) args.push('--branch', branchName)
        let entry = await cli.json(args)
        if (item.status === 'resolved') {
          entry = await cli.json(['feedback', 'resolve', entry.id, '--note', item.note])
        } else if (item.status === 'dismissed') {
          entry = await cli.json(['feedback', 'dismiss', entry.id, '--note', item.note])
        }
        feedbacks.push({
          id: entry.id,
          kind: entry.kind,
          status: entry.status,
          title: entry.title,
          branch: branchName,
        })
      }
    },
  )

  if (!registration) throw new Error('server-state 没有完成开发空间初始化')
  ctx.marker.serverState = {
    spaceId,
    spaceRoot: toManifestPath(ctx.out, registration.root),
    serverData: toManifestPath(ctx.out, serverData),
    tasks,
    branches,
    prs,
    feedbacks,
  }
  return ctx.marker.serverState
}
