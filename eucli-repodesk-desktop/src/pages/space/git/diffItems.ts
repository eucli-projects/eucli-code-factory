import { parseDiffFromFile } from '@pierre/diffs'
import type { FileContents, FileDiffMetadata } from '@pierre/diffs/react'
import type { GitContent, GitFileChange } from '../../../api/types.ts'
import type { FileEntry } from './FileDiffView.tsx'
import { filePairOf } from './filePair.ts'

/** 交给 CodeView 渲染的单个 diff 条目，带内容版本指纹，确保同名文件原地更新时触发重绘。 */
export type CodeViewDiffEntry = {
  id: string
  type: 'diff'
  version: number
  fileDiff: FileDiffMetadata
}

function isGitContentEqual(a: GitContent | undefined, b: GitContent | undefined): boolean {
  if (a === b) return true
  if (!a || !b) return false
  return a.kind === b.kind && a.text === b.text
}

/**
 * areFileEntriesEqual 比较两份按路径索引的文件内容表是否完全一致。
 * 轮询未发现磁盘改动时复用旧 Map 引用，避免无意义的 diff 重算与重绘。
 */
export function areFileEntriesEqual(a: Map<string, FileEntry>, b: Map<string, FileEntry>): boolean {
  if (a === b) return true
  if (a.size !== b.size) return false
  for (const [path, entryA] of a) {
    const entryB = b.get(path)
    if (!entryB) return false
    if (entryA.error !== entryB.error) return false
    if (!isGitContentEqual(entryA.before, entryB.before)) return false
    if (!isGitContentEqual(entryA.after, entryB.after)) return false
  }
  return true
}

function hashPart(h1: number, h2: number, text: string): [number, number] {
  let a = h1
  let b = h2
  const len = text.length
  a = Math.imul(a ^ len, 0x01000193)
  b = Math.imul(b ^ len, 0x85ebca6b)
  for (let i = 0; i < len; i += 1) {
    const code = text.charCodeAt(i)
    a = Math.imul(a ^ code, 0x01000193)
    b = Math.imul((b ^ code) + 0x9e3779b9, 0x85ebca6b)
  }
  return [a, b]
}

/**
 * contentVersion 基于旧/新两侧文件名与文本生成稳定的 53 位内容指纹。
 * CodeView 仅在 item.version 变化时刷新已有 id 的 diff 实例；用内容指纹而非递增计数，
 * 既能确保磁盘每次改动立刻刷新，又能在内容未变时保持零重绘。
 */
export function contentVersion(oldFile: FileContents | null, newFile: FileContents | null): number {
  let h1 = 0x811c9dc5
  let h2 = 0x243f6a88
  ;[h1, h2] = hashPart(h1, h2, oldFile ? '1' : '0')
  ;[h1, h2] = hashPart(h1, h2, oldFile?.name ?? '')
  ;[h1, h2] = hashPart(h1, h2, oldFile?.contents ?? '')
  ;[h1, h2] = hashPart(h1, h2, newFile ? '1' : '0')
  ;[h1, h2] = hashPart(h1, h2, newFile?.name ?? '')
  ;[h1, h2] = hashPart(h1, h2, newFile?.contents ?? '')
  return (h1 >>> 0) * 0x200000 + (h2 & 0x1fffff)
}

/**
 * buildCodeViewDiffItems 将变更清单与已取回的文件内容转换为 CodeView 条目数组。
 */
export function buildCodeViewDiffItems(
  changes: GitFileChange[],
  contents: Map<string, FileEntry>,
): CodeViewDiffEntry[] {
  const ready: CodeViewDiffEntry[] = []
  for (const change of changes) {
    const entry = contents.get(change.path)
    if (!entry || entry.error || !entry.before || !entry.after) continue
    const files = filePairOf(change, { before: entry.before, after: entry.after })
    if (files.kind === 'note') continue
    const oldFile = files.kind === 'deleted' || files.kind === 'both' ? files.oldFile : null
    const newFile = files.kind === 'added' || files.kind === 'both' ? files.newFile : null
    if (!oldFile && !newFile) continue
    ready.push({
      id: change.path,
      type: 'diff',
      version: contentVersion(oldFile, newFile),
      fileDiff: parseDiffFromFile(oldFile, newFile, { context: 4 }),
    })
  }
  return ready
}
