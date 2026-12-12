// 数据集标记与摘要：.eucli-testdata.json 既是「这个目录由本生成器创建」的凭证，
// 也是 verify-testdata 用来核对生成内容的唯一摘要。
import fs from 'node:fs'
import path from 'node:path'

import { GENERATOR, SCHEMA } from './catalog.mjs'
import { UsageError } from './errors.mjs'

export const MARKER_NAME = '.eucli-testdata.json'

export function markerPath(out) {
  return path.join(out, MARKER_NAME)
}

/**
 * 只读检查目录归属：
 *   absent  没有标记文件；
 *   ours    本生成器写入且结构可解析；
 *   foreign 标记存在但不是本生成器的；
 *   invalid 标记损坏，无法确认归属。
 */
export function inspectMarker(out) {
  const file = markerPath(out)
  if (!fs.existsSync(file)) return { state: 'absent', doc: null }
  let doc
  try {
    doc = JSON.parse(fs.readFileSync(file, 'utf8'))
  } catch (error) {
    return { state: 'invalid', doc: null, message: `标记文件 ${file} 无法解析：${error.message}` }
  }
  if (!doc || doc.generator !== GENERATOR || doc.schema !== SCHEMA) {
    return { state: 'foreign', doc: null, message: `目录 ${out} 的标记不属于 ${GENERATOR} v${SCHEMA}` }
  }
  return { state: 'ours', doc }
}

/** append/reset 必须能确认目录归属；否则拒绝动手。 */
export function requireOwnedMarker(out) {
  const inspected = inspectMarker(out)
  if (inspected.state === 'ours') return inspected.doc
  if (inspected.state === 'absent') {
    throw new UsageError(`目录 ${out} 没有本生成器标记 ${MARKER_NAME}；--append/--reset 只作用于本生成器创建的目录`)
  }
  throw new UsageError(inspected.message || `目录 ${out} 的标记无法确认归属，拒绝操作`)
}

export function newMarker({ seed, count, preset, requestedTopics }) {
  const now = new Date().toISOString()
  return {
    generator: GENERATOR,
    schema: SCHEMA,
    createdAt: now,
    updatedAt: now,
    seed,
    count,
    presets: preset ? [preset] : [],
    requestedTopics: [...requestedTopics],
    topics: [],
    skipped: [],
    base: null,
    upstreams: {},
    serverState: null,
    dirtyWorktree: null,
    bulkRandom: null,
    faults: null,
  }
}

/** 原子写入标记：先写临时文件再改名，半份摘要不会落盘。 */
export function writeMarker(out, marker) {
  marker.updatedAt = new Date().toISOString()
  const file = markerPath(out)
  const tmp = `${file}.tmp-${process.pid}`
  fs.writeFileSync(tmp, `${JSON.stringify(marker, null, 2)}\n`, 'utf8')
  fs.renameSync(tmp, file)
  return file
}

/** 摘要里的路径一律相对输出目录、用 / 分隔，数据集可以整体搬移。 */
export function toManifestPath(out, absolute) {
  return path.relative(out, absolute).split(path.sep).join('/')
}

/** 把摘要里的相对路径还原成本机绝对路径。 */
export function fromManifestPath(out, relative) {
  return path.resolve(out, ...relative.split('/'))
}

/** 为方便直接挂控制台，把隔离服务器的连接信息写到数据目录里。 */
export function writeConsoleConnection(out, profile) {
  const dir = path.join(out, 'console')
  fs.mkdirSync(dir, { recursive: true })
  const file = path.join(dir, 'connection.toml')
  fs.writeFileSync(
    file,
    `server = ${JSON.stringify(`http://127.0.0.1:${profile.port}`)}\nkey = ${JSON.stringify(profile.key)}\n`,
    'utf8',
  )
  return toManifestPath(out, file)
}

/** 汇总计数，供 generate 输出与验证方核对。 */
export function summaryCounts(marker) {
  const serverState = marker.serverState
  const bulk = marker.bulkRandom
  const batches = bulk?.batches || []
  return {
    upstreams: Object.keys(marker.upstreams || {}).length + (marker.base?.upstream ? 1 : 0),
    spaces: (serverState ? 1 : 0) + (bulk ? 1 : 0) + (marker.faults?.corruptSpace ? 1 : 0),
    tasks: (serverState?.tasks.length || 0) + batches.reduce((sum, batch) => sum + batch.tasks.length, 0),
    branches: (serverState?.branches.length || 0) + batches.reduce((sum, batch) => sum + batch.branches.length, 0),
    pullRequests: serverState?.prs.length || 0,
    feedback: (serverState?.feedbacks.length || 0) + batches.reduce((sum, batch) => sum + batch.feedbacks.length, 0),
    bulkBatches: batches.length,
    faultSamples: marker.faults ? Object.keys(marker.faults.sha256 || {}).length : 0,
  }
}
