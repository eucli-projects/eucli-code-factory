// 故障样本主题：冻结的损坏已登记仓库样本（零 .eucli-dev-space）。
//
// 样本本身永远不改动：生成完就把每个文件的 SHA256 记进 faults/samples.json，
// verify-testdata 只对副本做装载与负向验证，最后按同一份清单复核零篡改。
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'

import { fromManifestPath, toManifestPath } from '../dataset.mjs'
import { disableAutocrlf, git } from '../git.mjs'
import { connectCli, ensureServerData, withServer } from '../server.mjs'
import { buildUpstream } from '../testdata.mjs'

/** corrupt-space：真实服务登记三个目标，停服后把前两个改坏，第三个留作健康对照。 */
export async function runCorruptSpaceTopic(ctx) {
  const root = path.join(ctx.out, 'faults', 'corrupt-space')
  if (fs.existsSync(root)) {
    throw new Error(`故障样本目录 ${root} 已存在；请用 --reset 重建数据集`)
  }
  const serverData = path.join(root, 'server')
  const spacesParent = path.join(root, 'spaces')
  fs.mkdirSync(spacesParent, { recursive: true })

  const upstreamOut = path.join(ctx.workDir, 'faults-upstreams')
  const upstreams = {}
  for (const role of ['not-a-repo', 'broken-head', 'healthy']) {
    upstreams[role] = await buildUpstream({
      binary: ctx.bins.testdata,
      repoRoot: ctx.repoRoot,
      outDir: path.join(upstreamOut, role),
      scenario: 'basic',
      repo: role,
    })
  }

  // 1. 构造三个合法目标：前两个是普通仓库，第三个是带关联工作树的 dev-space。
  const notARepoDir = path.join(spacesParent, 'not-a-repo')
  const brokenHeadDir = path.join(spacesParent, 'broken-head')
  const healthySpaceDir = path.join(spacesParent, 'healthy-dev-space')
  const healthyMainDir = path.join(healthySpaceDir, 'healthy')
  const healthyWorktreeDir = path.join(healthySpaceDir, 'worktrees', 'feat-probe')

  await git(['clone', '-q', upstreams['not-a-repo'].repo, notARepoDir], { cwd: spacesParent })
  await git(['clone', '-q', upstreams['broken-head'].repo, brokenHeadDir], { cwd: spacesParent })
  fs.mkdirSync(path.join(healthySpaceDir, 'worktrees'), { recursive: true })
  await git(['clone', '-q', upstreams.healthy.repo, healthyMainDir], { cwd: spacesParent })
  await disableAutocrlf(healthyMainDir)
  await git(['worktree', 'add', '-q', '-b', 'feat/probe', healthyWorktreeDir, 'HEAD'], { cwd: healthyMainDir })

  await ensureServerData({ bins: ctx.bins, repoRoot: ctx.repoRoot, serverData })
  const spaces = {}
  await withServer(
    {
      bins: ctx.bins,
      repoRoot: ctx.repoRoot,
      serverData,
      logsDir: ctx.logDir,
      label: 'corrupt-space',
    },
    async ({ base, profile }) => {
      const { cli } = await connectCli({
        bins: ctx.bins,
        repoRoot: ctx.repoRoot,
        workDir: path.join(ctx.workDir, 'corrupt-space-client'),
        base,
        key: profile.key,
      })
      for (const [role, dir] of [
        ['not-a-repo', notARepoDir],
        ['broken-head', brokenHeadDir],
        ['healthy', healthySpaceDir],
      ]) {
        const registration = await cli.json(['space', 'register', dir])
        spaces[role] = {
          spaceId: registration.id,
          root: toManifestPath(ctx.out, registration.root),
        }
      }
    },
  )

  // 2. 停服后把前两个改坏：一个把 .git 替换成非法普通文件，一个损坏 .git/HEAD。
  fs.rmSync(path.join(notARepoDir, '.git'), { recursive: true, force: true })
  fs.writeFileSync(path.join(notARepoDir, '.git'), 'gitdir: ./broken-worktree-pointer\n', 'utf8')
  fs.writeFileSync(path.join(notARepoDir, 'CORRUPT_NOTE.txt'), 'replaced .git directory with invalid .git file for negative verification\n', 'utf8')
  fs.writeFileSync(path.join(brokenHeadDir, '.git', 'HEAD'), 'corrupted-head-without-valid-ref\n', 'utf8')
  fs.writeFileSync(path.join(brokenHeadDir, 'CORRUPT_NOTE.txt'), 'corrupted .git/HEAD for negative verification\n', 'utf8')

  const sampleRelative = space => toManifestPath(root, fromManifestPath(ctx.out, space.root))
  const manifest = {
    generator: 'eucli-testdata',
    serverData: toManifestPath(root, serverData),
    spaces: [
      {
        role: 'not-a-repo',
        spaceId: spaces['not-a-repo'].spaceId,
        root: sampleRelative(spaces['not-a-repo']),
        corrupt: 'invalid-.git-file',
        expect: '不是有效的主仓库目录',
      },
      {
        role: 'broken-head',
        spaceId: spaces['broken-head'].spaceId,
        root: sampleRelative(spaces['broken-head']),
        corrupt: '.git/HEAD',
        expect: 'HEAD',
      },
      {
        role: 'healthy',
        spaceId: spaces.healthy.spaceId,
        root: sampleRelative(spaces.healthy),
        branches: ['main', 'feat/probe'],
      },
    ],
  }
  fs.writeFileSync(path.join(root, 'manifest.json'), `${JSON.stringify(manifest, null, 2)}\n`, 'utf8')

  ctx.marker.faults = ctx.marker.faults || {}
  ctx.marker.faults.corruptSpace = {
    root: toManifestPath(ctx.out, root),
    manifest: toManifestPath(ctx.out, path.join(root, 'manifest.json')),
    serverData: toManifestPath(ctx.out, serverData),
    spaces,
  }
  return ctx.marker.faults.corruptSpace
}

// ---------------------------------------------------------------------------
// 样本哈希清单
// ---------------------------------------------------------------------------

function listFiles(root) {
  const out = []
  const walk = dir => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name)
      if (entry.isDirectory()) {
        if (entry.name === '.git') continue
        walk(full)
      } else if (entry.isFile()) {
        out.push(full)
      }
    }
  }
  walk(root)
  return out.sort((a, b) => a.localeCompare(b))
}

/** 对故障样本根下所有非 .git 文件做 SHA256；samples.json 自身不参与。 */
export function hashFaultTree(root) {
  const target = path.join(root, 'samples.json')
  const hashes = {}
  for (const file of listFiles(root)) {
    if (path.resolve(file) === path.resolve(target)) continue
    const rel = path.relative(root, file).split(path.sep).join('/')
    hashes[rel] = createHash('sha256').update(fs.readFileSync(file)).digest('hex')
  }
  return hashes
}

/** 写入 samples.json 并返回清单文档。 */
export function writeFaultSamplesHash(ctx) {
  const root = path.join(ctx.out, 'faults')
  if (!fs.existsSync(root)) return null
  const target = path.join(root, 'samples.json')
  const hashes = hashFaultTree(root)
  const doc = {
    generator: 'eucli-testdata',
    algorithm: 'sha256',
    files: hashes,
  }
  fs.writeFileSync(target, `${JSON.stringify(doc, null, 2)}\n`, 'utf8')
  ctx.marker.faults = ctx.marker.faults || {}
  ctx.marker.faults.samples = toManifestPath(ctx.out, target)
  ctx.marker.faults.sha256 = hashes
  return doc
}
