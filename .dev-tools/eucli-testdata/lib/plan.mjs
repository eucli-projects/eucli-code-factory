// bulk-random 的确定性计划：同一个种子、同一批次、同一规模，永远得到同一份
// 任务名、分支主题、提交说明与文件内容。空间 ID、提交号与时间戳不参与确定性承诺，
// 它们是真实服务端运行的自然产物。
import { createHash } from 'node:crypto'

const NOUNS = [
  'stream',
  'cache',
  'router',
  'schema',
  'worker',
  'panel',
  'queue',
  'index',
  'bridge',
  'ledger',
]

const TOPICS = [
  'pipeline',
  'adapter',
  'dashboard',
  'storage',
  'search',
  'render',
  'sync',
  'audit',
  'metrics',
  'bundle',
]

const KINDS = ['pain', 'bug', 'idea', 'doc']

/** mulberry32：小、稳定、可复现的 32 位伪随机数发生器。 */
export function mulberry32(seed) {
  let state = seed >>> 0
  return function next() {
    state = (state + 0x6d2b79f5) >>> 0
    let value = state
    value = Math.imul(value ^ (value >>> 15), value | 1)
    value ^= value + Math.imul(value ^ (value >>> 7), value | 61)
    return ((value ^ (value >>> 14)) >>> 0) / 4294967296
  }
}

function int(rand, min, max) {
  return min + Math.floor(rand() * (max - min + 1))
}

function sha256(text) {
  return createHash('sha256').update(text).digest('hex')
}

/**
 * 生成一批确定性数据计划。
 *
 * batch 参与种子混合：追加的新批次不会与上一批重复，但相同 batch 重跑结果一致。
 */
export function buildBulkPlan({ seed, batch, count }) {
  const rand = mulberry32((seed >>> 0) ^ Math.imul(batch, 0x9e3779b1))
  const entries = []
  for (let index = 1; index <= count; index += 1) {
    const slug = `${NOUNS[int(rand, 0, NOUNS.length - 1)]}-${index}`
    const topic = TOPICS[int(rand, 0, TOPICS.length - 1)]
    const commitCount = int(rand, 1, 2)
    const commits = []
    for (let c = 1; c <= commitCount; c += 1) {
      const countFiles = int(rand, 2, 4)
      const files = []
      for (let f = 1; f <= countFiles; f += 1) {
        const file = `stress/batch-${batch}/entry-${String(index).padStart(3, '0')}/file-${String(f).padStart(2, '0')}.md`
        files.push({
          path: file,
          content: [
            `# 批次 ${batch} / 条目 ${index} / 文件 ${f}`,
            '',
            `- 种子：${seed}`,
            `- 主题：${topic}`,
            `- 提交：${c}/${commitCount}`,
            `- 随机值：${rand().toFixed(8)}`,
            '',
          ].join('\n'),
        })
      }
      commits.push({
        message: `批量数据：第 ${batch} 批第 ${index} 条的第 ${c} 次提交`,
        files,
      })
    }
    const kind = KINDS[int(rand, 0, KINDS.length - 1)]
    const feedbackStatus = index % 5 === 0 ? 'dismissed' : index % 3 === 0 ? 'resolved' : 'open'
    entries.push({
      index,
      slug,
      topic,
      commits,
      feedback: {
        kind,
        status: feedbackStatus,
        title: `批量反馈 ${batch}-${String(index).padStart(2, '0')}：${topic}`,
        detail: `第 ${batch} 批第 ${index} 条由固定种子 ${seed} 生成，用于压力数据核对。`,
      },
    })
  }
  const digest = sha256(JSON.stringify({ seed, batch, count, entries }))
  return { seed, batch, count, entries, digest }
}

function byCodeUnit(a, b) {
  if (a === b) return 0
  return a < b ? -1 : 1
}

/** 对已生成的数据做内容摘要，排除空间 ID、提交号与时间戳。 */
export function contentDigest({ tasks, branches, feedbacks }) {
  const normalized = {
    tasks: [...tasks].sort(byCodeUnit),
    branches: branches
      .map(branch => ({
        name: branch.name,
        commits: branch.commits.map(commit => ({
          message: commit.message,
          files: commit.files.map(file => ({ path: file.path, content: file.content })),
        })),
      }))
      .sort((a, b) => byCodeUnit(a.name, b.name)),
    feedbacks: feedbacks
      .map(item => ({ kind: item.kind, status: item.status, title: item.title, detail: item.detail }))
      .sort((a, b) => byCodeUnit(a.title, b.title)),
  }
  return sha256(JSON.stringify(normalized))
}
