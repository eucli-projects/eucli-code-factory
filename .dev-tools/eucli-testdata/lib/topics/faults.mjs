// 故障样本主题：冻结的损坏适配器与损坏空间数据。
//
// 样本本身永远不改动：生成完就把每个文件的 SHA256 记进 faults/samples.json，
// verify-testdata 只对副本做装载与负向验证，最后按同一份清单复核零篡改。
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'

import { fromManifestPath, toManifestPath } from '../dataset.mjs'
import { git } from '../git.mjs'
import { connectCli, ensureServerData, withServer } from '../server.mjs'
import { buildUpstream } from '../testdata.mjs'

const CONTRACT_2 = `contract = 2

[app]
name = "legacy-app"
ports = 1

[commands]
deps = "npm install"
`

const UNKNOWN_KEY = `contract = 4

[commands]
deps = "npm install"
`

const BROKEN_CONFIG_TOML = `format = 2
id = "broken

repo = "broken-config"
main-branch = "main
`

const BROKEN_PRS_JSON = `{
  "nextSeq": 2,
  "items": [
`

async function initRepo(dir, files) {
  fs.mkdirSync(dir, { recursive: true })
  await git(['init', '-q', '-b', 'main'], { cwd: dir })
  for (const [rel, content] of Object.entries(files)) {
    const full = path.join(dir, ...rel.split('/'))
    fs.mkdirSync(path.dirname(full), { recursive: true })
    fs.writeFileSync(full, content, 'utf8')
  }
  await git(['add', '-A'], { cwd: dir })
  await git(['commit', '-q', '-m', '冻结故障样本'], { cwd: dir })
}

const ADAPTER_BASE = {
  'README.md': '# 故障样本仓库\n\n这个仓库里的适配器清单是故意写坏的，用于验证拒收路径。\n',
  'app/main.go': 'package main\n\nfunc main() {}\n',
  '.gitignore': "*.local\n",
}

/** corrupt-adapter：两个冻结的上游仓库，各自带一份非法适配器清单。 */
export async function runCorruptAdapterTopic(ctx) {
  const root = path.join(ctx.out, 'faults', 'corrupt-adapter')
  if (fs.existsSync(root)) {
    throw new Error(`故障样本目录 ${root} 已存在；请用 --reset 重建数据集`)
  }
  const variants = [
    {
      name: 'contract-2',
      expect: '请按契约 4 重写',
      manifest: CONTRACT_2,
      description: '非法契约版本：contract = 2，旧格式键也一并保留',
    },
    {
      name: 'unknown-key',
      expect: '无法识别',
      manifest: UNKNOWN_KEY,
      description: '契约 4 但带未知键 [commands]',
    },
  ]
  for (const variant of variants) {
    const dir = path.join(root, variant.name)
    await initRepo(dir, {
      ...ADAPTER_BASE,
      '.dev-tools/adapter.toml': variant.manifest,
    })
  }
  ctx.marker.faults = ctx.marker.faults || {}
  ctx.marker.faults.corruptAdapter = {
    root: toManifestPath(ctx.out, root),
    variants: variants.map(variant => ({
      name: variant.name,
      repo: toManifestPath(ctx.out, path.join(root, variant.name)),
      expect: variant.expect,
      description: variant.description,
    })),
  }
  return ctx.marker.faults.corruptAdapter
}

/** corrupt-space：真实服务初始化三个空间，停服后把其中两个改坏，第三个留作健康对照。 */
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
  for (const role of ['broken-config', 'broken-ledger', 'healthy']) {
    upstreams[role] = await buildUpstream({
      binary: ctx.bins.testdata,
      repoRoot: ctx.repoRoot,
      outDir: path.join(upstreamOut, role),
      scenario: 'basic',
      repo: role,
    })
  }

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
      for (const role of ['broken-config', 'broken-ledger', 'healthy']) {
        const registration = await cli.json(['init', upstreams[role].repo], { cwd: spacesParent })
        spaces[role] = {
          spaceId: registration.id,
          root: toManifestPath(ctx.out, registration.root),
        }
      }

      const ledgerTask = await cli.json(['task', 'new', 'ledger', '--space', spaces['broken-ledger'].spaceId])
      const ledgerBranch = await cli.json([
        'branch', 'new', `${ledgerTask.name}/probe`, '--space', spaces['broken-ledger'].spaceId,
      ])
      const ledgerPr = await cli.json([
        'pr', 'create',
        '--title', '损坏账本样本',
        '--desc', '这条 PR 所在的账本稍后会被改坏。',
        ledgerBranch.branch,
        '--space', spaces['broken-ledger'].spaceId,
      ])
      spaces['broken-ledger'].tasks = [ledgerTask.name]
      spaces['broken-ledger'].branches = [ledgerBranch.branch]
      spaces['broken-ledger'].prs = [ledgerPr.id]

      const healthy = spaces.healthy
      const healthyTask = await cli.json(['task', 'new', 'healthy', '--space', healthy.spaceId])
      const healthyBranch = await cli.json([
        'branch', 'new', `${healthyTask.name}/probe`, '--space', healthy.spaceId,
      ])
      const healthyPr = await cli.json([
        'pr', 'create',
        '--title', '健康对照 PR',
        '--desc', '健康空间用于确认故障样本没有波及正常数据。',
        healthyBranch.branch,
        '--space', healthy.spaceId,
      ])
      const healthyFeedback = await cli.json([
        'feedback', 'add',
        '--kind', 'idea',
        '--title', '健康对照反馈',
        '--detail', '健康空间里的反馈必须始终可读。',
        '--space', healthy.spaceId,
        '--branch', healthyBranch.branch,
      ])
      healthy.tasks = [healthyTask.name]
      healthy.branches = [healthyBranch.branch]
      healthy.prs = [healthyPr.id]
      healthy.feedbacks = [healthyFeedback.id]
    },
  )

  const brokenConfigRoot = fromManifestPath(ctx.out, spaces['broken-config'].root)
  const brokenLedgerRoot = fromManifestPath(ctx.out, spaces['broken-ledger'].root)
  fs.writeFileSync(path.join(brokenConfigRoot, '.eucli-dev-space', 'eucli-dev-space.toml'), BROKEN_CONFIG_TOML, 'utf8')
  fs.writeFileSync(path.join(brokenLedgerRoot, '.eucli-dev-space', 'registry', 'prs.json'), BROKEN_PRS_JSON, 'utf8')

  // manifest.json 位于样本根目录：其中所有路径都相对样本根，样本可整体搬移。
  const sampleRelative = space => toManifestPath(root, fromManifestPath(ctx.out, space.root))
  const manifest = {
    generator: 'eucli-testdata',
    serverData: toManifestPath(root, serverData),
    spaces: [
      {
        role: 'broken-config',
        spaceId: spaces['broken-config'].spaceId,
        root: sampleRelative(spaces['broken-config']),
        corrupt: 'eucli-dev-space.toml',
        expect: '格式错误',
      },
      {
        role: 'broken-ledger',
        spaceId: spaces['broken-ledger'].spaceId,
        root: sampleRelative(spaces['broken-ledger']),
        corrupt: 'registry/prs.json',
        expect: '解析',
        tasks: spaces['broken-ledger'].tasks,
        branches: spaces['broken-ledger'].branches,
        prs: spaces['broken-ledger'].prs,
      },
      {
        role: 'healthy',
        spaceId: spaces.healthy.spaceId,
        root: sampleRelative(spaces.healthy),
        tasks: spaces.healthy.tasks,
        branches: spaces.healthy.branches,
        prs: spaces.healthy.prs,
        feedbacks: spaces.healthy.feedbacks,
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
