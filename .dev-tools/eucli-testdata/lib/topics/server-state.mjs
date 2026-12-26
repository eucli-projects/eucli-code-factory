// server-state：构造标准多分支 dev-space（不含 .eucli-dev-space）与普通本地 Git 仓库，
// 并用真实隔离 eucli-cfd 与 eucli-cf 完成只读登记。
import fs from 'node:fs'
import path from 'node:path'

import { fromManifestPath, toManifestPath } from '../dataset.mjs'
import { commitFiles, disableAutocrlf, git, gitOutput, isWorktreeClean } from '../git.mjs'
import { connectCli, withServer } from '../server.mjs'

const SPACE_NAME = 'gitview-dev-space'
const ORDINARY_REPO_NAME = 'ordinary-repo'
const UNCHECKED_OUT_BRANCH = 'archive/notes'

// 固定演示分支计划：前两条提交用于浏览历史，第三条留给 dirty-worktree。
const PLAN = [
  {
    name: 'feat/stream-api',
    dir: 'feat-stream-api',
    dirtyTarget: false,
    commits: [
      {
        message: '演示：实现流式接口',
        files: {
          'app/stream.go': 'package main\n\n// Stream 是演示用的流式接口。\nfunc Stream() string {\n\treturn "stream"\n}\n',
        },
      },
      {
        message: '演示：补充流式接口说明',
        files: {
          'docs/stream.md': '# 流式接口\n\n这一节由测试数据生成器写入，用于验证提交历史与文件详情。\n',
        },
      },
    ],
  },
  {
    name: 'feat/console-ui',
    dir: 'feat-console-ui',
    dirtyTarget: false,
    commits: [
      {
        message: '演示：调整控制台布局',
        files: {
          'app/layout.go': 'package main\n\n// Layout 是演示用的布局描述。\nfunc Layout() string {\n\treturn "layout"\n}\n',
        },
      },
    ],
  },
  {
    name: 'sandbox/scratch',
    dir: 'sandbox-scratch',
    dirtyTarget: true,
    commits: [
      {
        message: '演示：沙箱分支的起步提交',
        files: {
          'sandbox/notes.md': '# 沙箱分支\n\n这条分支专门承载未提交改动。\n',
        },
      },
    ],
  },
]

export async function runServerStateTopic(ctx) {
  const upstream = ctx.marker.upstreams.gitview
  if (!upstream) throw new Error('server-state 依赖 gitview 上游仓库，但摘要里没有它')
  const basic = ctx.marker.base?.upstream
  if (!basic) throw new Error('server-state 需要基底的最小上游仓库，但摘要里没有它')
  const serverData = fromManifestPath(ctx.out, 'server')
  if (!fs.existsSync(path.join(serverData, 'server.toml'))) {
    throw new Error(`server-state 需要基底服务数据目录，但 ${serverData} 尚未初始化`)
  }

  const spacesParent = path.join(ctx.out, 'spaces')
  const spaceRoot = path.join(spacesParent, SPACE_NAME)
  const ordinaryRoot = path.join(spacesParent, ORDINARY_REPO_NAME)
  for (const dir of [spaceRoot, ordinaryRoot]) {
    if (fs.existsSync(dir)) {
      throw new Error(`目录 ${dir} 已存在；如果是上次中断的产物，请用 --reset 重建数据集`)
    }
  }
  fs.mkdirSync(spacesParent, { recursive: true })

  // 1. 构造零配置多分支 dev-space（gitview-dev-space/gitview + worktrees/*）。
  const mainRepo = path.join(spaceRoot, 'gitview')
  const worktreesDir = path.join(spaceRoot, 'worktrees')
  fs.mkdirSync(worktreesDir, { recursive: true })
  await git(['clone', '-q', fromManifestPath(ctx.out, upstream.repo), mainRepo], { cwd: spacesParent })
  await disableAutocrlf(mainRepo)

  const branches = []
  for (const entry of PLAN) {
    const worktree = path.join(worktreesDir, entry.dir)
    await git(['worktree', 'add', '-q', '-b', entry.name, worktree, 'HEAD'], { cwd: mainRepo })
    const commitRecords = []
    for (const commit of entry.commits) {
      await commitFiles({ worktree, files: commit.files, message: commit.message })
      commitRecords.push({
        message: commit.message,
        files: Object.keys(commit.files).map(file => ({ path: file, content: commit.files[file] })),
      })
    }
    if (!(await isWorktreeClean(worktree))) {
      throw new Error(`分支 ${entry.name} 提交后工作树仍不干净`)
    }
    const head = await gitOutput(['rev-parse', 'HEAD'], { cwd: worktree })
    branches.push({
      name: entry.name,
      worktree: toManifestPath(ctx.out, worktree),
      commit: head,
      commits: commitRecords,
      dirtyTarget: entry.dirtyTarget,
    })
  }
  // 额外创建一个未检出的本地分支，验证只读历史查看能力。
  await git(['branch', UNCHECKED_OUT_BRANCH, 'HEAD'], { cwd: mainRepo })

  // 2. 构造普通本地 Git 仓库（含主分支 + 额外本地分支）。
  await git(['clone', '-q', fromManifestPath(ctx.out, basic.repo), ordinaryRoot], { cwd: spacesParent })
  await disableAutocrlf(ordinaryRoot)
  await git(['branch', 'feat/local-only', 'HEAD'], { cwd: ordinaryRoot })

  // 3. 通过真实 eucli-cfd 与 eucli-cf 登记两者（不创建 .eucli-dev-space）。
  let devSpaceReg
  let repoReg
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
      devSpaceReg = await cli.json(['space', 'register', spaceRoot])
      repoReg = await cli.json(['space', 'register', ordinaryRoot])
    },
  )

  if (!devSpaceReg || !repoReg) throw new Error('server-state 没有完成仓库登记')
  if (fs.existsSync(path.join(spaceRoot, '.eucli-dev-space'))) {
    throw new Error('登记过程不应创建 .eucli-dev-space 目录')
  }

  ctx.marker.serverState = {
    spaceId: devSpaceReg.id,
    spaceRoot: toManifestPath(ctx.out, devSpaceReg.root),
    repoSpaceId: repoReg.id,
    repoSpaceRoot: toManifestPath(ctx.out, repoReg.root),
    serverData: toManifestPath(ctx.out, serverData),
    uncheckedOutBranch: UNCHECKED_OUT_BRANCH,
    branches,
  }
  return ctx.marker.serverState
}
