import type { FilePreview, FileScope } from '../../../api/types.ts'

/** 文本文件的换行风格：编辑区内部统一使用 LF，落盘时自动还原原文件换行风格，避免污染 Git diff。 */
export type LineEnding = '\n' | '\r\n'

/** EditSession 描述当前正在编辑的单个实时磁盘文本文件会话。 */
export type EditSession = {
  fileKey: string
  baseText: string
  baseHash: string
  eol: LineEnding
  draft: string
}

/** 判断路径是否落在 .git 内部元数据目录下（与服务端 ValidateWritablePath 保持同源规则）。 */
export function isGitInternalPath(relPath: string): boolean {
  if (!relPath) return false
  return relPath.split('/').includes('.git')
}

/**
 * isPreviewEditable 判断当前文件预览是否允许在客户端编辑：
 * 仅实时磁盘上的常规文本文件（含 0 字节空文件）且不在 .git 内部目录下允许编辑。
 */
export function isPreviewEditable(preview: FilePreview | undefined): boolean {
  if (!preview) return false
  if (preview.source !== 'disk') return false
  if (preview.entryKind !== 'file') return false
  if (preview.content.kind !== 'text') return false
  if (!preview.contentHash) return false
  return !isGitInternalPath(preview.path)
}

/**
 * detectLineEnding 检测原文本的换行风格：
 * 仅当文本包含 CRLF 且不存在孤立 LF 时判定为 CRLF，其余统一按 LF 处理。
 */
export function detectLineEnding(raw: string): LineEnding {
  if (!raw.includes('\r\n')) return '\n'
  const withoutCrlf = raw.replace(/\r\n/g, '')
  return withoutCrlf.includes('\n') ? '\n' : '\r\n'
}

/** normalizeToLf 将文本中的 CRLF 归一为 LF 供编辑区展示与编辑。 */
export function normalizeToLf(raw: string): string {
  return raw.replace(/\r\n/g, '\n')
}

/** restoreLineEnding 按原文件换行风格还原文本，供保存到磁盘。 */
export function restoreLineEnding(lfText: string, eol: LineEnding): string {
  const normalized = normalizeToLf(lfText)
  return eol === '\r\n' ? normalized.replace(/\n/g, '\r\n') : normalized
}

/** buildEditFileKey 构造当前文件会话的唯一标识键，防止切文件或切视图时串台。 */
export function buildEditFileKey(space: string, viewValue: string, path: string): string {
  return [space, viewValue, path].join('\u0000')
}

/**
 * updateEditSession 处理编辑区文本输入：
 * - 若已有当前文件会话：更新草稿；若改回与磁盘当前基线完全一致且外部未改动，自动回到干净状态（null）。
 * - 若尚无当前文件会话：从可编辑的 preview 初始化会话并记录基线文本、基线哈希与原换行风格。
 */
export function updateEditSession(
  current: EditSession | null,
  fileKey: string,
  preview: FilePreview | undefined,
  nextDraft: string,
): EditSession | null {
  const normalizedDraft = normalizeToLf(nextDraft)
  if (current && current.fileKey === fileKey) {
    const unchangedFromBase = normalizedDraft === current.baseText
    const diskUnchanged =
      preview !== undefined &&
      preview.entryKind === 'file' &&
      preview.content.kind === 'text' &&
      preview.contentHash === current.baseHash
    if (unchangedFromBase && diskUnchanged) {
      return null
    }
    return { ...current, draft: normalizedDraft }
  }

  if (!isPreviewEditable(preview) || !preview) return null
  const rawBase = preview.content.text ?? ''
  const eol = detectLineEnding(rawBase)
  const baseText = normalizeToLf(rawBase)
  if (normalizedDraft === baseText) return null
  return {
    fileKey,
    baseText,
    baseHash: preview.contentHash ?? '',
    eol,
    draft: normalizedDraft,
  }
}

/** isSessionDirty 判断给定文件键当前是否存在未保存改动。 */
export function isSessionDirty(session: EditSession | null, fileKey: string): boolean {
  return session !== null && session.fileKey === fileKey
}

/**
 * hasExternalDiskChange 判断在存在未保存会话期间，磁盘上的最新预览是否已经偏离编辑基线。
 */
export function hasExternalDiskChange(
  session: EditSession | null,
  fileKey: string,
  selectedPath: string,
  preview: FilePreview | undefined,
): boolean {
  if (!session || session.fileKey !== fileKey || !preview) return false
  if (preview.path !== selectedPath) return false
  if (preview.entryKind !== 'file' || preview.content.kind !== 'text') return true
  return Boolean(preview.contentHash) && preview.contentHash !== session.baseHash
}

/** buildSaveParams 构造 files.save 请求参数，自动按原文件换行风格还原正文。 */
export function buildSaveParams(args: {
  space: string
  repo?: string
  scope: FileScope
  target: string | undefined
  path: string
  draft: string
  eol: LineEnding
  expectedHash?: string
  force?: boolean
}): {
  space: string
  repo?: string
  scope: FileScope
  target?: string
  path: string
  content: string
  expectedHash?: string
  force?: boolean
} {
  return {
    space: args.space,
    repo: args.scope === 'target' ? args.repo : undefined,
    scope: args.scope,
    target: args.scope === 'target' ? args.target : undefined,
    path: args.path,
    content: restoreLineEnding(args.draft, args.eol),
    expectedHash: args.force ? undefined : args.expectedHash,
    force: args.force ? true : undefined,
  }
}

/** detectIndent 根据当前文件内容粗略推断 Tab 键缩进串（含制表符缩进时沿用 \t，否则用两个空格）。 */
export function detectIndent(text: string): string {
  return /^\t/m.test(text) ? '\t' : '  '
}

/** insertIndentAtSelection 在编辑区当前选区插入缩进并返回新的文本与光标位置。 */
export function insertIndentAtSelection(
  text: string,
  start: number,
  end: number,
  indent?: string,
): { value: string; cursor: number } {
  const safeStart = Math.max(0, Math.min(start, text.length))
  const safeEnd = Math.max(safeStart, Math.min(end, text.length))
  const unit = indent ?? detectIndent(text)
  const value = text.slice(0, safeStart) + unit + text.slice(safeEnd)
  return { value, cursor: safeStart + unit.length }
}
