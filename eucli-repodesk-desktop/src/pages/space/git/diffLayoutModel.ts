import type { ChangeContent, ContextContent, FileDiffMetadata, Hunk } from '@pierre/diffs'

/** Diff 对比排布模式：行内统一（默认）、上下分栏（上旧下新）、左右分栏（左旧右新）。 */
export type DiffLayoutMode = 'unified' | 'stacked' | 'split'

export const DIFF_LAYOUT_OPTIONS: { value: DiffLayoutMode; label: string }[] = [
  { value: 'unified', label: '行内统一' },
  { value: 'stacked', label: '上下分栏' },
  { value: 'split', label: '左右分栏' },
]

export function parseDiffLayoutMode(raw: unknown): DiffLayoutMode | undefined {
  if (raw === 'unified' || raw === 'stacked' || raw === 'split') return raw
  return undefined
}

function countChars(lines: readonly string[]): number {
  let total = 0
  for (const line of lines) total += line.length
  return total
}

type ProjectedChunk = {
  startLineIndex: number
  totalLines: number
  changeLines: number
  content: (ContextContent | ChangeContent)[]
  noEOFCR: boolean
}

/**
 * 将单个 hunk 投影到指定一侧，产出严格满足 DiffRowCursor 游标推进规则的子段：
 * - 对 'new' 侧：addition 游标随 context 与 addition 同步递增，无需切分；
 * - 对 'old' 侧：unified 模式下 context 行号从 addition 游标读取，而纯删除块只推进 deletion 游标，
 *   因此在删除块后紧跟后续块时切分为 collapsedBefore=0 的相邻子 hunk，使两侧游标严格对齐且零多余分隔条。
 */
function buildSideChunks(
  hunk: Hunk,
  side: 'old' | 'new',
): ProjectedChunk[] {
  const noEOFCR = side === 'old' ? hunk.noEOFCRDeletions : hunk.noEOFCRAdditions
  const chunks: ProjectedChunk[] = []
  let current: ProjectedChunk | null = null

  const pushChunk = (): void => {
    if (current && current.content.length > 0 && current.totalLines > 0) {
      chunks.push(current)
    }
    current = null
  }

  for (const item of hunk.hunkContent) {
    if (item.type === 'context') {
      if (item.lines <= 0) continue
      const idx = side === 'old' ? item.deletionLineIndex : item.additionLineIndex
      if (!current) {
        current = { startLineIndex: idx, totalLines: 0, changeLines: 0, content: [], noEOFCR: false }
      }
      current.content.push({
        type: 'context',
        lines: item.lines,
        deletionLineIndex: idx,
        additionLineIndex: idx,
      })
      current.totalLines += item.lines
      continue
    }

    if (side === 'old') {
      if (item.deletions <= 0) continue
      if (!current) {
        current = {
          startLineIndex: item.deletionLineIndex,
          totalLines: 0,
          changeLines: 0,
          content: [],
          noEOFCR: false,
        }
      }
      current.content.push({
        type: 'change',
        deletions: item.deletions,
        deletionLineIndex: item.deletionLineIndex,
        additions: 0,
        additionLineIndex: item.deletionLineIndex,
      })
      current.changeLines += item.deletions
      current.totalLines += item.deletions
      // 删除块后切分：若后续还有 context/deletion，新子 hunk 会重同步 addition 游标至真实旧行号。
      pushChunk()
      continue
    }

    if (item.additions <= 0) continue
    if (!current) {
      current = {
        startLineIndex: item.additionLineIndex,
        totalLines: 0,
        changeLines: 0,
        content: [],
        noEOFCR: false,
      }
    }
    current.content.push({
      type: 'change',
      deletions: 0,
      deletionLineIndex: item.additionLineIndex,
      additions: item.additions,
      additionLineIndex: item.additionLineIndex,
    })
    current.changeLines += item.additions
    current.totalLines += item.additions
  }

  pushChunk()
  if (chunks.length > 0 && noEOFCR) {
    chunks[chunks.length - 1].noEOFCR = true
  }
  return chunks
}

function resolveProjectedType(
  originalType: FileDiffMetadata['type'],
  side: 'old' | 'new',
): FileDiffMetadata['type'] {
  if (side === 'old' && originalType === 'deleted') return 'deleted'
  if (side === 'new' && originalType === 'new') return 'new'
  return 'change'
}

function buildProjectedHunk(
  chunk: ProjectedChunk,
  sourceHunk: Hunk,
  side: 'old' | 'new',
  lineOffset: number,
  collapsedBefore: number,
  isFirst: boolean,
): Hunk {
  const startNum = chunk.startLineIndex + 1
  return {
    collapsedBefore,
    deletionStart: startNum,
    deletionCount: chunk.totalLines,
    deletionLines: side === 'old' ? chunk.changeLines : 0,
    deletionLineIndex: chunk.startLineIndex,
    additionStart: startNum,
    additionCount: chunk.totalLines,
    additionLines: side === 'new' ? chunk.changeLines : 0,
    additionLineIndex: chunk.startLineIndex,
    hunkContent: chunk.content,
    hunkContext: isFirst ? sourceHunk.hunkContext : undefined,
    hunkSpecs: isFirst ? sourceHunk.hunkSpecs : undefined,
    splitLineStart: lineOffset,
    splitLineCount: chunk.totalLines,
    unifiedLineStart: lineOffset,
    unifiedLineCount: chunk.totalLines,
    noEOFCRDeletions: side === 'old' ? chunk.noEOFCR : false,
    noEOFCRAdditions: side === 'new' ? chunk.noEOFCR : false,
  }
}

/**
 * 将双侧 FileDiffMetadata 无损投影为单侧（仅旧版本或仅新版本）的统一 Diff 模型，
 * 供「上下分栏」模式的上（变更前）与下（变更后）两块独立面板使用：
 * - 上块保留真实旧文件行号、上下文与红色删除高亮，绝不混入新增行；
 * - 下块保留真实新文件行号、上下文与绿色新增高亮，绝不混入删除行；
 * - 若该侧文件不存在（如纯新增文件的旧侧或纯删除文件的新侧），返回 null 由视图呈现柔和提示。
 */
export function projectDiffSide(
  fileDiff: FileDiffMetadata,
  side: 'old' | 'new',
): FileDiffMetadata | null {
  if (side === 'old' && fileDiff.type === 'new') return null
  if (side === 'new' && fileDiff.type === 'deleted') return null

  const sourceLines = side === 'old' ? fileDiff.deletionLines : fileDiff.additionLines
  const charCount = countChars(sourceLines)
  const projectedHunks: Hunk[] = []
  let lineOffset = 0
  let prevSideEnd = 0

  for (const hunk of fileDiff.hunks) {
    const chunks = buildSideChunks(hunk, side)
    for (let i = 0; i < chunks.length; i += 1) {
      const chunk = chunks[i]
      const collapsedBefore = i === 0 ? Math.max(0, chunk.startLineIndex - prevSideEnd) : 0
      projectedHunks.push(buildProjectedHunk(chunk, hunk, side, lineOffset, collapsedBefore, i === 0))
      lineOffset += chunk.totalLines
      prevSideEnd = chunk.startLineIndex + chunk.totalLines
    }
  }

  return {
    ...fileDiff,
    name: side === 'old' ? (fileDiff.prevName ?? fileDiff.name) : fileDiff.name,
    prevName: undefined,
    type: resolveProjectedType(fileDiff.type, side),
    hunks: projectedHunks,
    splitLineCount: lineOffset,
    unifiedLineCount: lineOffset,
    deletionLines: sourceLines,
    additionLines: sourceLines,
    deletionCharacterCount: charCount,
    additionCharacterCount: charCount,
    cacheKey: fileDiff.cacheKey ? `${fileDiff.cacheKey}:side-${side}` : undefined,
  }
}
