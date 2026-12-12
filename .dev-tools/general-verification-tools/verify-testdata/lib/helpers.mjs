// verify-testdata 的纯函数助手：数据集摘要读取、故障样本搬迁、SHA256 复核。
// 不启动进程、不碰网络，单元测试可以直接覆盖。
import fs from 'node:fs'
import path from 'node:path'

import { inspectMarker } from '../../../eucli-testdata/lib/dataset.mjs'
import { hashFaultTree } from '../../../eucli-testdata/lib/topics/faults.mjs'

export { hashFaultTree }

/** 读取本生成器写下的摘要；目录不属于本生成器时立即失败。 */
export function loadDataset(out) {
  const inspected = inspectMarker(out)
  if (inspected.state !== 'ours') {
    throw new Error(`不是 eucli-testdata 数据集：${out}（${inspected.message || inspected.state}）`)
  }
  return inspected.doc
}

/** 只保留确定性与规模相关的字段，便于比较同种子两次生成。 */
export function bulkSummary(marker) {
  const batches = marker.bulkRandom?.batches || []
  return batches.map(batch => ({
    batch: batch.batch,
    seed: batch.seed,
    count: batch.count,
    planDigest: batch.planDigest,
    contentDigest: batch.contentDigest,
    tasks: [...batch.tasks],
    branches: batch.branches.map(branch => branch.name).sort(),
    feedbacks: batch.feedbacks.map(item => `${item.kind}:${item.status}:${item.title}`).sort(),
  }))
}

/** 递归复制；目录不存在时创建。 */
export function copyTree(source, target) {
  fs.cpSync(source, target, { recursive: true, force: true })
  return target
}

/**
 * 把故障样本复制到工作目录并做机械搬迁：
 *   - 服务画像端口改成租约端口，Key 保持不变；
 *   - spaces.json 的绝对根路径改成工作副本里的相对位置。
 * 原样本一个字节都不动。
 */
export function relocateFaultSample({ sampleRoot, workRoot, port, spaces }) {
  copyTree(sampleRoot, workRoot)
  const serverData = path.join(workRoot, 'server')
  const profileFile = path.join(serverData, 'service-profile.json')
  const profile = JSON.parse(fs.readFileSync(profileFile, 'utf8'))
  if (typeof profile.key !== 'string' || profile.key === '') throw new Error('故障样本服务画像缺少 key')
  profile.port = port
  fs.writeFileSync(profileFile, `${JSON.stringify(profile, null, 2)}\n`, 'utf8')

  const spacesFile = path.join(serverData, 'spaces.json')
  const registrations = JSON.parse(fs.readFileSync(spacesFile, 'utf8'))
  const byId = new Map(spaces.map(space => [space.spaceId, space]))
  const rewritten = registrations.map(entry => {
    const known = byId.get(entry.id)
    if (!known) throw new Error(`故障样本 spaces.json 含未登记空间 ${entry.id}`)
    const root = path.resolve(workRoot, ...known.root.split('/').map(part => part))
    if (!fs.existsSync(root)) throw new Error(`故障样本空间不存在：${root}`)
    return { id: entry.id, root }
  })
  fs.writeFileSync(spacesFile, `${JSON.stringify(rewritten, null, 2)}\n`, 'utf8')
  return { workRoot, serverData, profile }
}

/**
 * 复核故障样本零篡改：声明清单与实际树必须逐文件一致。
 * 返回结构化差异，调用方据此断言。
 */
export function compareFaultHashes(root, declared) {
  const actual = hashFaultTree(root)
  const expected = declared || {}
  const changed = []
  const missing = []
  for (const [file, hash] of Object.entries(expected)) {
    if (!(file in actual)) missing.push(file)
    else if (actual[file] !== hash) changed.push(file)
  }
  const extra = Object.keys(actual).filter(file => !(file in expected))
  return {
    ok: changed.length === 0 && missing.length === 0 && extra.length === 0,
    count: Object.keys(expected).length,
    changed,
    missing,
    extra,
  }
}
