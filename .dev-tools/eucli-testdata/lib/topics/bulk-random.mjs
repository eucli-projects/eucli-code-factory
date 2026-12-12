// bulk-random：固定种子的批量压力数据。任务、分支、提交、文件与反馈全部由真实
// eucli-cfd / eucli-cf 写盘；同一批次的计划与内容摘要可复现，追加时批次递增。
import fs from 'node:fs'
import path from 'node:path'

import { fromManifestPath, toManifestPath } from '../dataset.mjs'
import { commitFiles, disableAutocrlf } from '../git.mjs'
import { buildBulkPlan, contentDigest } from '../plan.mjs'
import { connectCli, withServer } from '../server.mjs'

const SPACE_NAME = 'basic-dev-space'

export async function runBulkRandomTopic(ctx) {
  const basic = ctx.marker.base?.upstream
  if (!basic) throw new Error('bulk-random 需要基底的最小上游仓库，但摘要里没有它')
  const serverData = fromManifestPath(ctx.out, 'server')
  if (!fs.existsSync(path.join(serverData, 'server.toml'))) {
    throw new Error(`bulk-random 需要基底服务数据目录，但 ${serverData} 尚未初始化`)
  }
  const spacesParent = path.join(ctx.out, 'spaces')
  fs.mkdirSync(spacesParent, { recursive: true })
  const spaceRoot = path.join(spacesParent, SPACE_NAME)

  const previous = ctx.marker.bulkRandom
  if (!previous && fs.existsSync(spaceRoot)) {
    throw new Error(`开发空间 ${spaceRoot} 已存在但摘要里没有 bulk-random 记录；请用 --reset 重建数据集`)
  }
  if (previous && !fs.existsSync(spaceRoot)) {
    throw new Error(`摘要记录的 bulk-random 开发空间不存在：${spaceRoot}；请用 --reset 重建数据集`)
  }

  const batch = (previous?.batches.length || 0) + 1
  const plan = buildBulkPlan({
    seed: ctx.options.seed,
    batch,
    count: ctx.options.count,
  })

  const tasks = []
  const branches = []
  const feedbacks = []
  let spaceId = previous?.spaceId
  let spaceRootManifest = previous?.spaceRoot

  await withServer(
    {
      bins: ctx.bins,
      repoRoot: ctx.repoRoot,
      serverData,
      logsDir: ctx.logDir,
      label: `bulk-random-${batch}`,
    },
    async ({ base, profile }) => {
      const { cli } = await connectCli({
        bins: ctx.bins,
        repoRoot: ctx.repoRoot,
        workDir: path.join(ctx.workDir, `bulk-client-${batch}`),
        base,
        key: profile.key,
      })

      if (!spaceId) {
        const registration = await cli.json(['init', fromManifestPath(ctx.out, basic.repo)], { cwd: spacesParent })
        spaceId = registration.id
        spaceRootManifest = toManifestPath(ctx.out, registration.root)
      } else {
        const status = await cli.json(['status', '--space', spaceId])
        if (status.id !== spaceId) throw new Error(`bulk-random 开发空间 ${spaceId} 读回不一致`)
      }
      const root = fromManifestPath(ctx.out, spaceRootManifest)
      await disableAutocrlf(path.join(root, path.basename(fromManifestPath(ctx.out, basic.repo))))

      for (const entry of plan.entries) {
        const task = await cli.json(['task', 'new', entry.slug, '--space', spaceId])
        tasks.push(task.name)

        const branchName = `${task.name}/${entry.topic}`
        const opened = await cli.json(['branch', 'new', branchName, '--space', spaceId])
        const commitRecords = []
        for (const commit of entry.commits) {
          const files = {}
          for (const file of commit.files) files[file.path] = file.content
          await commitFiles({ worktree: opened.worktree, files, message: commit.message })
          commitRecords.push(commit)
        }
        branches.push({
          name: branchName,
          worktree: toManifestPath(ctx.out, opened.worktree),
          commits: commitRecords,
        })

        const feedback = await cli.json([
          'feedback', 'add',
          '--kind', entry.feedback.kind,
          '--title', entry.feedback.title,
          '--detail', entry.feedback.detail,
          '--space', spaceId,
          '--branch', branchName,
        ])
        let final = feedback
        if (entry.feedback.status === 'resolved') {
          final = await cli.json(['feedback', 'resolve', feedback.id, '--note', '批量数据：已处理'])
        } else if (entry.feedback.status === 'dismissed') {
          final = await cli.json(['feedback', 'dismiss', feedback.id, '--note', '批量数据：暂不采纳'])
        }
        feedbacks.push({
          id: final.id,
          kind: final.kind,
          status: final.status,
          title: final.title,
          detail: final.detail,
        })
      }
    },
  )

  const record = {
    batch,
    seed: plan.seed,
    count: plan.count,
    planDigest: plan.digest,
    contentDigest: contentDigest({ tasks, branches, feedbacks }),
    tasks,
    branches: branches.map(branch => ({ name: branch.name, worktree: branch.worktree })),
    feedbacks,
  }
  if (previous) {
    previous.batches.push(record)
    ctx.marker.bulkRandom = previous
  } else {
    ctx.marker.bulkRandom = {
      spaceId,
      spaceRoot: spaceRootManifest,
      serverData: toManifestPath(ctx.out, serverData),
      batches: [record],
    }
  }
  return record
}
