// 生成编排：模式判定（新建/追加/重置）、基底铺设、按依赖顺序执行主题、
// 每个主题完成后落一份摘要检查点。
import fs from 'node:fs'
import path from 'node:path'

import { DEFAULT_COUNT, DEFAULT_SEED, TOPICS } from './catalog.mjs'
import {
  inspectMarker,
  markerPath,
  newMarker,
  requireOwnedMarker,
  summaryCounts,
  toManifestPath,
  writeConsoleConnection,
  writeMarker,
} from './dataset.mjs'
import { UsageError } from './errors.mjs'
import { gitOutput, isGitRepository } from './git.mjs'
import { ensureServerData } from './server.mjs'
import { buildUpstream } from './testdata.mjs'
import { runBulkRandomTopic } from './topics/bulk-random.mjs'
import { runCorruptAdapterTopic, runCorruptSpaceTopic, writeFaultSamplesHash } from './topics/faults.mjs'
import { runDirtyWorktreeTopic } from './topics/dirty-worktree.mjs'
import { runServerStateTopic } from './topics/server-state.mjs'
import { runUpstreamTopic } from './topics/upstream.mjs'

const TOPIC_HANDLERS = {
  'server-state': runServerStateTopic,
  'dirty-worktree': runDirtyWorktreeTopic,
  'bulk-random': runBulkRandomTopic,
  'corrupt-adapter': runCorruptAdapterTopic,
  'corrupt-space': runCorruptSpaceTopic,
}

const REPEATABLE = new Set(['bulk-random'])

function isNonEmptyDir(dir) {
  return fs.existsSync(dir) && fs.readdirSync(dir).length > 0
}

async function ensureBase(ctx) {
  const serverData = path.join(ctx.out, 'server')
  const profile = await ensureServerData({
    bins: ctx.bins,
    repoRoot: ctx.repoRoot,
    serverData,
  })

  let upstream = ctx.marker.base?.upstream || null
  const upstreamRoot = path.join(ctx.out, 'upstream', 'basic')
  const upstreamRepo = path.join(upstreamRoot, 'basic')
  if (!upstream || !isGitRepository(upstreamRepo)) {
    if (fs.existsSync(upstreamRoot) && !isGitRepository(upstreamRepo)) {
      throw new Error(`基底上游目录 ${upstreamRoot} 已存在但不是 Git 仓库；请用 --reset 重建数据集`)
    }
    if (isGitRepository(upstreamRepo)) {
      upstream = {
        root: toManifestPath(ctx.out, upstreamRoot),
        repo: toManifestPath(ctx.out, upstreamRepo),
        scenario: 'basic',
        mainBranch: 'main',
        head: await gitOutput(['rev-parse', 'HEAD'], { cwd: upstreamRepo }),
      }
    } else {
      const built = await buildUpstream({
        binary: ctx.bins.testdata,
        repoRoot: ctx.repoRoot,
        outDir: upstreamRoot,
        scenario: 'basic',
        repo: 'basic',
      })
      upstream = {
        root: toManifestPath(ctx.out, built.root),
        repo: toManifestPath(ctx.out, built.repo),
        scenario: built.scenario,
        mainBranch: built.mainBranch,
        head: built.head,
      }
    }
  }
  ctx.marker.base = {
    serverData: toManifestPath(ctx.out, serverData),
    serverPort: profile.port,
    upstream,
    consoleConnection: writeConsoleConnection(ctx.out, profile),
  }
  return ctx.marker.base
}

async function runTopic(ctx, topic) {
  const kind = TOPICS[topic].kind
  if (kind === 'upstream') return runUpstreamTopic(ctx, topic)
  const handler = TOPIC_HANDLERS[topic]
  if (!handler) throw new Error(`主题 ${topic} 没有执行器`)
  return handler(ctx)
}

/**
 * 执行一次生成。
 *
 * options: { out, preset, topics, seed, count, append, reset, seedExplicit, countExplicit }
 */
export async function generate(options, { repoRoot, bins, logDir, workDir }) {
  const out = options.out
  const inspected = inspectMarker(out)

  if (options.append && options.reset) {
    throw new UsageError('--append 与 --reset 互斥，只能选一个')
  }

  let mode
  let marker
  if (options.reset) {
    if (inspected.state !== 'ours') {
      requireOwnedMarker(out) // 统一抛出可读的拒绝理由
    }
    fs.rmSync(out, { recursive: true, force: true })
    fs.mkdirSync(out, { recursive: true })
    marker = newMarker({
      seed: options.seed,
      count: options.count,
      preset: options.preset,
      requestedTopics: options.topics,
    })
    mode = 'reset'
  } else if (options.append) {
    marker = requireOwnedMarker(out)
    mode = 'append'
    if (options.seedExplicit) marker.seed = options.seed
    if (options.countExplicit) marker.count = options.count
    if (options.preset && !marker.presets.includes(options.preset)) marker.presets.push(options.preset)
    for (const topic of options.topics) {
      if (!marker.requestedTopics.includes(topic)) marker.requestedTopics.push(topic)
    }
  } else {
    if (isNonEmptyDir(out)) {
      throw new UsageError(`输出目录已存在且非空：${out}；要继续追加请用 --append，要重建请用 --reset`)
    }
    fs.mkdirSync(out, { recursive: true })
    marker = newMarker({
      seed: options.seed,
      count: options.count,
      preset: options.preset,
      requestedTopics: options.topics,
    })
    mode = 'fresh'
  }

  // 追加模式沿用数据集记录的口径，除非命令行显式覆盖。
  const seed = marker.seed ?? DEFAULT_SEED
  const count = marker.count ?? DEFAULT_COUNT
  marker.seed = seed
  marker.count = count

  const ctx = {
    out,
    repoRoot,
    bins,
    workDir,
    logDir,
    options: { ...options, seed, count },
    marker,
  }

  const executed = []
  const skipped = []
  if (options.needsBase) {
    await ensureBase(ctx)
    writeMarker(out, marker)
  }

  for (const topic of options.topics) {
    if (marker.topics.includes(topic) && !REPEATABLE.has(topic)) {
      skipped.push(topic)
      marker.skipped = marker.skipped.filter(item => item.topic !== topic)
      marker.skipped.push({ topic, reason: 'already-generated', at: new Date().toISOString() })
      continue
    }
    await runTopic(ctx, topic)
    marker.topics.push(topic)
    executed.push(topic)
    writeMarker(out, marker)
  }

  const ranFaultTopic = executed.some(topic => TOPICS[topic].kind === 'fault')
  const samplesFile = path.join(out, 'faults', 'samples.json')
  if (marker.faults && (ranFaultTopic || !fs.existsSync(samplesFile))) {
    writeFaultSamplesHash(ctx)
  }

  writeMarker(out, marker)
  return {
    status: 'ok',
    mode,
    out,
    preset: options.preset || null,
    seed,
    count,
    topics: options.topics,
    executed,
    skipped,
    marker: markerPath(out),
    counts: summaryCounts(marker),
  }
}
