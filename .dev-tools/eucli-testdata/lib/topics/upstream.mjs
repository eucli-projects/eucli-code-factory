// 上游 Git 仓库主题：直接复用 eucli-cf-testdata 的固定场景，不另造一套。
import fs from 'node:fs'
import path from 'node:path'

import { TOPICS } from '../catalog.mjs'
import { toManifestPath } from '../dataset.mjs'
import { gitOutput, isGitRepository } from '../git.mjs'
import { buildUpstream } from '../testdata.mjs'

export async function runUpstreamTopic(ctx, topic) {
  const spec = TOPICS[topic]
  const root = path.join(ctx.out, 'upstream', topic)
  const repoName = topic
  const repoDir = path.join(root, repoName)

  let info
  if (isGitRepository(repoDir)) {
    // append 时复用既有上游；不重复构造，也不覆盖。
    info = {
      root: toManifestPath(ctx.out, root),
      repo: toManifestPath(ctx.out, repoDir),
      scenario: spec.scenario,
      mainBranch: 'main',
      head: await gitOutput(['rev-parse', 'HEAD'], { cwd: repoDir }),
    }
  } else {
    if (fs.existsSync(root)) {
      throw new Error(`上游目录 ${root} 已存在但不是 Git 仓库；请用 --reset 重建数据集`)
    }
    const built = await buildUpstream({
      binary: ctx.bins.testdata,
      repoRoot: ctx.repoRoot,
      outDir: root,
      scenario: spec.scenario,
      repo: repoName,
    })
    info = {
      root: toManifestPath(ctx.out, built.root),
      repo: toManifestPath(ctx.out, built.repo),
      scenario: built.scenario,
      mainBranch: built.mainBranch,
      head: built.head,
      branches: built.branches.map(branch => branch.name),
    }
  }
  ctx.marker.upstreams[topic] = info
  return info
}
