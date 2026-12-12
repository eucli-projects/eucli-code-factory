// dirty-worktree：在 server-state 留出的分支工作树上造全套未提交改动。
// 复用 eucli-cf-testdata dirty，再用同一条 verify 只读核对，两次结果必须一致。
import { fromManifestPath, toManifestPath } from '../dataset.mjs'
import { isWorktreeClean } from '../git.mjs'
import { applyDirty, verifyDirty } from '../testdata.mjs'

const sorted = list => [...list].sort()

export async function runDirtyWorktreeTopic(ctx) {
  const state = ctx.marker.serverState
  if (!state) throw new Error('dirty-worktree 依赖 server-state，但摘要里没有开发空间')
  const target = state.branches.find(branch => branch.dirtyTarget)
  if (!target) throw new Error('server-state 没有标记可承载脏改动的分支')

  const worktree = fromManifestPath(ctx.out, target.worktree)
  if (!(await isWorktreeClean(worktree))) {
    throw new Error(`分支工作树 ${worktree} 不干净；dirty-worktree 需要从干净状态开始`)
  }

  const generated = await applyDirty({
    binary: ctx.bins.testdata,
    repoRoot: ctx.repoRoot,
    worktree,
  })
  const verified = await verifyDirty({
    binary: ctx.bins.testdata,
    repoRoot: ctx.repoRoot,
    worktree,
  })
  if (
    JSON.stringify(sorted(generated.staged)) !== JSON.stringify(sorted(verified.staged)) ||
    JSON.stringify(sorted(generated.unstaged)) !== JSON.stringify(sorted(verified.unstaged))
  ) {
    throw new Error(`dirty 与 verify 的清单不一致：dirty=${JSON.stringify(generated)} verify=${JSON.stringify(verified)}`)
  }

  ctx.marker.dirtyWorktree = {
    spaceId: state.spaceId,
    branch: target.name,
    worktree: toManifestPath(ctx.out, worktree),
    staged: sorted(verified.staged),
    unstaged: sorted(verified.unstaged),
  }
  return ctx.marker.dirtyWorktree
}
