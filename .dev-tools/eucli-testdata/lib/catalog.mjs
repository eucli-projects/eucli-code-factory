// 能力清单：预设、主题、依赖与默认参数。list 输出与参数解析共用这一份事实来源，
// 任何新主题只在这里登记一次。
import { UsageError, requireArgument } from './errors.mjs'

export const GENERATOR = 'eucli-testdata'
export const SCHEMA = 2
export const DEFAULT_SEED = 20261212
export const DEFAULT_COUNT = 6
export const MIN_COUNT = 1
export const MAX_COUNT = 100

// 主题的规范顺序：无论用户以什么顺序给出，都按这个顺序生成，保证可复现。
export const TOPIC_ORDER = [
  'gitview',
  'conflict',
  'manyfiles',
  'huge',
  'server-state',
  'dirty-worktree',
  'bulk-random',
  'corrupt-space',
]

const upstream = (scenario, description) => ({
  kind: 'upstream',
  scenario,
  requires: [],
  description,
})

export const TOPICS = {
  gitview: upstream(
    'gitview',
    '改名、删除、二进制、大文件、跨行改动与多段提交说明的上游 Git 仓库',
  ),
  conflict: upstream('conflict', '主分支与分支改同一行、合并必然冲突的上游 Git 仓库'),
  manyfiles: upstream('manyfiles', '一次提交改动 40 个文件的上游 Git 仓库'),
  huge: upstream('huge', '1500 个文件、含一次改 1200 个文件提交的上游 Git 仓库'),
  'server-state': {
    kind: 'server',
    scenario: null,
    requires: ['gitview'],
    description: '用真实 eucli-cfd 与 eucli-cf 登记多分支 dev-space（零 .eucli-dev-space）与普通本地 Git 仓库',
  },
  'dirty-worktree': {
    kind: 'dirty',
    scenario: null,
    requires: ['server-state'],
    description: '在 server-state 留出的分支工作树上造已暂存/未暂存/未跟踪脏改动并自核',
  },
  'bulk-random': {
    kind: 'bulk',
    scenario: null,
    requires: [],
    description: '固定种子批量生成多工作树、多提交与多文件并登记到隔离服务器，支持批次追加',
  },
  'corrupt-space': {
    kind: 'fault',
    scenario: null,
    requires: [],
    description: '冻结的损坏登记样本：丢失 .git 的目录与损坏 HEAD 的仓库，并附健康对照开发空间',
  },
}

export const PRESETS = {
  minimal: {
    description: '只铺必备基底：合法 eucli-cfd 数据目录 + 最小上游 Git 仓库',
    topics: [],
    base: true,
  },
  showcase: {
    description: '基底 + 高质量 Git 视图仓库 + 双形态登记（dev-space 与普通仓库）+ 脏改动',
    topics: ['gitview', 'server-state', 'dirty-worktree'],
    base: true,
  },
  stress: {
    description: '基底 + 固定种子批量多工作树数据（默认 6 条；需要超大提交时叠加 huge 主题）',
    topics: ['bulk-random'],
    base: true,
  },
  faults: {
    description: '仅冻结故障样本（损坏登记样本 + 健康对照），不含基底',
    topics: ['corrupt-space'],
    base: false,
  },
}

/** 校验一个主题名。 */
export function assertTopic(name) {
  requireArgument(Object.hasOwn(TOPICS, name), `未知主题 ${name}；可选：${TOPIC_ORDER.join('、')}`)
  return name
}

/** 校验一个预设名。 */
export function assertPreset(name) {
  requireArgument(Object.hasOwn(PRESETS, name), `未知预设 ${name}；可选：${Object.keys(PRESETS).join('、')}`)
  return name
}

/**
 * 把预设与主题解析成一次生成实际要执行的主题集合。
 *
 * 依赖自动补齐（server-state → gitview、dirty-worktree → server-state），
 * 结果按 TOPIC_ORDER 排序，保证同样输入总是同样的执行顺序。
 */
export function resolveSelection({ preset, topics = [] } = {}) {
  let presetName = null
  const requested = []
  if (preset !== undefined && preset !== null) {
    presetName = assertPreset(preset)
    requested.push(...PRESETS[presetName].topics)
  }
  for (const topic of topics) requested.push(assertTopic(topic))

  const resolved = new Set()
  const queue = [...requested]
  while (queue.length > 0) {
    const topic = queue.shift()
    if (resolved.has(topic)) continue
    resolved.add(topic)
    for (const dependency of TOPICS[topic].requires) queue.push(dependency)
  }
  const ordered = TOPIC_ORDER.filter(topic => resolved.has(topic))
  const presetBase = presetName ? PRESETS[presetName].base : false
  const needsBase = presetBase || ordered.some(topic => TOPICS[topic].kind !== 'fault')
  return { preset: presetName, topics: ordered, needsBase }
}

/** list --json 的稳定结构。 */
export function catalogDocument() {
  const presets = {}
  for (const name of Object.keys(PRESETS)) {
    presets[name] = { ...PRESETS[name] }
  }
  const topics = {}
  for (const name of TOPIC_ORDER) {
    topics[name] = { ...TOPICS[name] }
  }
  return {
    generator: GENERATOR,
    schema: SCHEMA,
    defaultSeed: DEFAULT_SEED,
    defaultCount: DEFAULT_COUNT,
    countRange: { min: MIN_COUNT, max: MAX_COUNT },
    modes: {
      fresh: '目录不存在或为空时直接生成；目录非空会拒绝，避免覆盖',
      append: '在既有标记的目录上防重追加；普通主题已存在时跳过，bulk-random 递增批次',
      reset: '校验本生成器标记后清空目录并重建；陌生目录一律拒绝',
    },
    marker: '.eucli-testdata.json',
    presets,
    topics,
  }
}

/** 解析并校验种子与计数，供命令行与测试共用。 */
export function normalizeSeed(raw) {
  const seed = Number(raw)
  if (!Number.isSafeInteger(seed)) throw new UsageError(`--seed 必须是安全整数，实际为 ${raw}`)
  return seed
}

export function normalizeCount(raw) {
  const count = Number(raw)
  if (!Number.isSafeInteger(count) || count < MIN_COUNT || count > MAX_COUNT) {
    throw new UsageError(`--count 必须是 ${MIN_COUNT}-${MAX_COUNT} 之间的整数，实际为 ${raw}`)
  }
  return count
}
