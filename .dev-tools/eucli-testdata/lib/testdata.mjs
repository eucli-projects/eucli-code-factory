// 仓内 eucli-cf-testdata 的薄封装：上游仓库构造与工作树脏改动全部走同一套 Go 能力，
// 不在这里另写一份 Git 场景。
import { runProcess, sanitizedEnv } from '../../general-verification-tools/lib/runtime.mjs'

function parseJson(label, stdout) {
  try {
    return JSON.parse(stdout)
  } catch {
    throw new Error(`${label} 的输出不是 JSON：${stdout.trim() || '<空>'}`)
  }
}

/** 构造一个上游 Git 仓库，返回 Go 侧报告的构造结果。 */
export async function buildUpstream({ binary, repoRoot, outDir, scenario, repo, branches = 1, timeoutMs = 300_000 }) {
  const result = await runProcess(
    binary,
    ['build', '-out', outDir, '-scenario', scenario, '-branches', String(branches), '-repo', repo],
    {
      cwd: repoRoot,
      env: sanitizedEnv(),
      label: `eucli-cf-testdata build ${scenario}`,
      timeoutMs,
    },
  )
  return parseJson('eucli-cf-testdata build', result.stdout)
}

/** 在工作树里造脏改动；命令内部已经用 git 自核过一遍。 */
export async function applyDirty({ binary, repoRoot, worktree, timeoutMs = 120_000 }) {
  const result = await runProcess(binary, ['dirty', '-worktree', worktree], {
    cwd: repoRoot,
    env: sanitizedEnv(),
    label: 'eucli-cf-testdata dirty',
    timeoutMs,
  })
  return parseJson('eucli-cf-testdata dirty', result.stdout)
}

/** 只读核对工作树的脏改动。 */
export async function verifyDirty({ binary, repoRoot, worktree, timeoutMs = 60_000 }) {
  const result = await runProcess(binary, ['verify', '-worktree', worktree], {
    cwd: repoRoot,
    env: sanitizedEnv(),
    label: 'eucli-cf-testdata verify',
    timeoutMs,
  })
  return parseJson('eucli-cf-testdata verify', result.stdout)
}
