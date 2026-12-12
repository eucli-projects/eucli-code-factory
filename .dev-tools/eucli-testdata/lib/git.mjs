// 生成器自己写盘时用的 Git 助手：固定身份、关闭换行转换、一次提交只纳入指定文件。
import fs from 'node:fs'
import path from 'node:path'

import { runProcess, sanitizedEnv } from '../../general-verification-tools/lib/runtime.mjs'

const AUTHOR = '测试数据'

export function gitEnv() {
  return sanitizedEnv({
    GIT_AUTHOR_NAME: AUTHOR,
    GIT_AUTHOR_EMAIL: 'testdata@example.com',
    GIT_COMMITTER_NAME: AUTHOR,
    GIT_COMMITTER_EMAIL: 'testdata@example.com',
    GIT_CONFIG_NOSYSTEM: '1',
  })
}

/** 在指定目录执行 git；core.autocrlf 固定关闭，避免 Windows 换行策略改变内容。 */
export function git(args, { cwd, allowFailure = false, timeoutMs = 120_000 } = {}) {
  return runProcess('git', ['-c', 'core.autocrlf=false', ...args], {
    cwd,
    env: gitEnv(),
    label: `git ${args.join(' ')}`,
    allowFailure,
    timeoutMs,
  })
}

export async function gitOutput(args, options) {
  const result = await git(args, options)
  return result.stdout.trim()
}

/** 在仓库或工作树里关掉换行转换；开发空间后续的 dirty 自核依赖这一设置。 */
export async function disableAutocrlf(repoDir) {
  await git(['config', 'core.autocrlf', 'false'], { cwd: repoDir })
}

/** 写入若干文件后只暂存这些路径并提交一次。 */
export async function commitFiles({ worktree, files, message }) {
  const paths = []
  for (const [rel, content] of Object.entries(files)) {
    const full = path.join(worktree, ...rel.split('/'))
    fs.mkdirSync(path.dirname(full), { recursive: true })
    fs.writeFileSync(full, content, 'utf8')
    paths.push(rel)
  }
  await git(['add', '--', ...paths], { cwd: worktree })
  await git(['commit', '-q', '-m', message], { cwd: worktree })
  return paths
}

export async function isWorktreeClean(worktree) {
  const status = await gitOutput(['status', '--porcelain=v1', '-uall'], { cwd: worktree })
  return status === ''
}

/** 是否已经是 Git 仓库（用于 append 时识别既有上游）。 */
export function isGitRepository(dir) {
  return fs.existsSync(path.join(dir, '.git'))
}
