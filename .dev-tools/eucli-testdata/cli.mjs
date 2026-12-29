#!/usr/bin/env node
// eucli-testdata 统一入口：生成可观察、可复现的 RepoDesk 测试数据集。
//
// 生成内容全部由真实契约写盘：基底服务数据来自 eucli-rdd setup，上游仓库与脏改动
// 来自 eucli-rd-testdata，服务端状态来自隔离 eucli-rdd + eucli-rd。
// 本文件只做参数解析与结果输出；能力清单、路径防线、主题实现分别在 lib/ 下。
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

import { catalogDocument, DEFAULT_COUNT, DEFAULT_SEED, normalizeCount, normalizeSeed, resolveSelection } from './lib/catalog.mjs'
import { UsageError } from './lib/errors.mjs'
import { generate } from './lib/generate.mjs'
import { resolveBinaries } from './lib/binaries.mjs'
import { detectHostDataDirs, findRepoRoot, resolveSafeOutput } from './lib/paths.mjs'

const repoRoot = findRepoRoot(path.dirname(fileURLToPath(import.meta.url)))

const usage = `用法：
  node .dev-tools/eucli-testdata/cli.mjs list [--json]
  node .dev-tools/eucli-testdata/cli.mjs generate --out <目录> [选项]
  node .dev-tools/eucli-testdata/cli.mjs --help

动作：
  list      输出稳定的能力清单（预设、主题、默认种子、默认计数与模式说明）
  generate  在 --out 指定目录生成测试数据

generate 选项：
  --out <目录>        输出目录（必填；空路径、源码树内、系统目录、主目录与宿主机数据目录一律拒绝）
  --preset <预设>     预设组合：${Object.keys(catalogDocument().presets).join('、')}（默认 minimal）
  --topic <主题>      主题，可重复；与预设取并集，依赖自动补齐
  --seed <整数>       批量数据种子（默认 ${DEFAULT_SEED}）
  --count <整数>      bulk-random 每批条数（默认 ${DEFAULT_COUNT}，范围 1-100）
  --append            在既有标记目录上防重追加
  --reset             校验标记后清空并重建
  --json              输出机器可读 JSON

退出码：0 成功；1 生成失败；2 参数或路径不合法。`

function printUsage(stream) {
  stream.write(`${usage}\n`)
}

function takeValue(argv, index, name) {
  const value = argv[index + 1]
  if (value === undefined || value.startsWith('--')) {
    throw new UsageError(`${name} 缺少取值`)
  }
  return value
}

function parseListArgs(argv) {
  let json = false
  for (const arg of argv) {
    if (arg === '--json') json = true
    else if (arg === '-h' || arg === '--help') return { help: true, json }
    else throw new UsageError(`list 不认识参数 ${arg}`)
  }
  return { help: false, json }
}

function parseGenerateArgs(argv) {
  const options = {
    out: '',
    preset: undefined,
    topics: [],
    seed: DEFAULT_SEED,
    count: DEFAULT_COUNT,
    seedExplicit: false,
    countExplicit: false,
    append: false,
    reset: false,
    json: false,
  }
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i]
    switch (arg) {
      case '-h':
      case '--help':
        return { help: true }
      case '--json':
        options.json = true
        break
      case '--append':
        options.append = true
        break
      case '--reset':
        options.reset = true
        break
      case '--out':
        options.out = takeValue(argv, i, '--out')
        i += 1
        break
      case '--preset':
        options.preset = takeValue(argv, i, '--preset')
        i += 1
        break
      case '--topic':
        options.topics.push(takeValue(argv, i, '--topic'))
        i += 1
        break
      case '--seed': {
        const value = takeValue(argv, i, '--seed')
        options.seed = normalizeSeed(value)
        options.seedExplicit = true
        i += 1
        break
      }
      case '--count': {
        const value = takeValue(argv, i, '--count')
        options.count = normalizeCount(value)
        options.countExplicit = true
        i += 1
        break
      }
      default:
        if (arg.startsWith('--out=')) {
          options.out = arg.slice('--out='.length)
        } else if (arg.startsWith('--preset=')) {
          options.preset = arg.slice('--preset='.length)
        } else if (arg.startsWith('--topic=')) {
          options.topics.push(arg.slice('--topic='.length))
        } else if (arg.startsWith('--seed=')) {
          options.seed = normalizeSeed(arg.slice('--seed='.length))
          options.seedExplicit = true
        } else if (arg.startsWith('--count=')) {
          options.count = normalizeCount(arg.slice('--count='.length))
          options.countExplicit = true
        } else if (arg.startsWith('-')) {
          throw new UsageError(`未知参数：${arg}`)
        } else {
          throw new UsageError(`多余的参数：${arg}`)
        }
    }
  }
  if (!options.out) throw new UsageError('generate 必须用 --out 指定输出目录')
  if (options.append && options.reset) throw new UsageError('--append 与 --reset 互斥，只能选一个')
  if (options.preset === undefined && options.topics.length === 0) options.preset = 'minimal'
  return { help: false, options }
}

function describeTopic(name, topic) {
  const requires = topic.requires?.length ? `（依赖 ${topic.requires.join('、')}）` : ''
  return `  ${name.padEnd(16)} [${topic.kind.padEnd(8)}] ${topic.description}${requires}`
}

function printCatalog() {
  const doc = catalogDocument()
  process.stdout.write(`预设：\n`)
  for (const [name, preset] of Object.entries(doc.presets)) {
    const topics = preset.topics.length ? preset.topics.join(' + ') : '仅基底'
    process.stdout.write(`  ${name.padEnd(10)} ${topics}\n`)
  }
  process.stdout.write(`\n主题：\n`)
  for (const [name, topic] of Object.entries(doc.topics)) printTopicLine(name, topic)
  process.stdout.write(`\n默认种子 ${doc.defaultSeed}；默认计数 ${doc.defaultCount}；计数范围 ${doc.countRange.min}-${doc.countRange.max}\n`)
}

function printTopicLine(name, topic) {
  const line = describeTopic(name, topic)
  process.stdout.write(`${line}\n`)
}

async function runList(options) {
  if (options.help) {
    printUsage(process.stdout)
    return 0
  }
  const doc = catalogDocument()
  if (options.json) {
    process.stdout.write(`${JSON.stringify(doc, null, 2)}\n`)
  } else {
    printCatalog()
  }
  return 0
}

async function runGenerate(parsed) {
  const options = parsed.options
  const detection = detectHostDataDirs({ repoRoot })
  if (detection.warning) process.stderr.write(`[eucli-testdata] 警告：${detection.warning}\n`)

  // 先校验路径，再谈构建与生成：非法路径不触发任何副作用。
  const out = resolveSafeOutput(options.out, { repoRoot, hostDataDirs: detection.dirs })
  const selection = resolveSelection({ preset: options.preset, topics: options.topics })
  const bins = resolveBinaries(repoRoot)
  const workDir = fs.mkdtempSync(path.join(os.tmpdir(), 'eucli-testdata-work-'))
  const logDir = path.join(workDir, 'logs')
  fs.mkdirSync(logDir, { recursive: true })

  try {
    const result = await generate(
      {
        out,
        preset: selection.preset,
        topics: selection.topics,
        needsBase: selection.needsBase,
        seed: options.seed,
        count: options.count,
        seedExplicit: options.seedExplicit,
        countExplicit: options.countExplicit,
        append: options.append,
        reset: options.reset,
      },
      { repoRoot, bins, logDir, workDir },
    )
    if (options.json) {
      process.stdout.write(`${JSON.stringify(result, null, 2)}\n`)
    } else {
      printGenerateResult(result)
    }
    return 0
  } finally {
    fs.rmSync(workDir, { recursive: true, force: true })
  }
}

function printGenerateResult(result) {
  process.stdout.write(`已在 ${result.out} 生成测试数据（${result.mode}）\n`)
  process.stdout.write(`  种子 ${result.seed}；计数 ${result.count}\n`)
  process.stdout.write(`  主题：${result.executed.length ? result.executed.join('、') : '无'}\n`)
  if (result.skipped.length) process.stdout.write(`  已存在跳过：${result.skipped.join('、')}\n`)
  const counts = result.counts
  process.stdout.write(
    `  上游 ${counts.upstreams}；空间 ${counts.spaces}；任务 ${counts.tasks}；分支 ${counts.branches}；PR ${counts.pullRequests}；反馈 ${counts.feedback}；故障样本文件 ${counts.faultSamples}\n`,
  )
  process.stdout.write(`  摘要：${result.marker}\n`)
}

async function main() {
  const argv = process.argv.slice(2)
  if (argv.length === 0) {
    printUsage(process.stderr)
    return 2
  }
  if (argv[0] === '-h' || argv[0] === '--help' || argv[0] === 'help') {
    printUsage(process.stdout)
    return 0
  }
  const command = argv[0]
  if (command === 'list') {
    return runList(parseListArgs(argv.slice(1)))
  }
  if (command === 'generate') {
    const parsed = parseGenerateArgs(argv.slice(1))
    if (parsed.help) {
      printUsage(process.stdout)
      return 0
    }
    return runGenerate(parsed)
  }
  throw new UsageError(`未知动作 ${command}`)
}

main()
  .then(code => {
    process.exitCode = code
  })
  .catch(error => {
    if (error instanceof UsageError) {
      process.stderr.write(`${error.message}\n\n${usage}\n`)
      process.exitCode = 2
      return
    }
    process.stderr.write(`生成失败：${error?.message || error}\n`)
    if (process.env.EUCLI_TESTDATA_DEBUG === '1') process.stderr.write(`${error?.stack || ''}\n`)
    process.exitCode = 1
  })
