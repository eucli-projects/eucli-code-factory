import type { BranchStatus, FileEntry, FileScope, FileSourceKind, Status } from '../../../api/types.ts'
import { spaceRootLabel } from '../../../format.ts'

export type FileViewChoice = {
  scope: FileScope
  target: string
}

export type FileViewOption = {
  value: string
  scope: FileScope
  target: string
  label: string
  source: FileSourceKind
  viewable: boolean
  disabledReason?: string
}

export type DirectoryState = {
  entries: FileEntry[]
  hiddenIgnoredCount: number
  loading: boolean
  error?: string
}

export type FlatTreeNode =
  | { kind: 'entry'; key: string; depth: number; entry: FileEntry; expanded: boolean; loading: boolean }
  | { kind: 'loading'; key: string; depth: number; dirPath: string }
  | { kind: 'error'; key: string; depth: number; dirPath: string; message: string }
  | { kind: 'empty'; key: string; depth: number; dirPath: string }
  | { kind: 'folded'; key: string; depth: number; dirPath: string; count: number }

export type BreadcrumbSegment = {
  label: string
  path: string
  isLast: boolean
}

const TARGET_PREFIX = 'target:'

/** 把 scope 与 target 编码为下拉框的唯一 value。 */
export function encodeViewChoice(scope: FileScope, target: string): string {
  return scope === 'space' ? 'space' : `${TARGET_PREFIX}${target}`
}

/** 把下拉框 value 解码回 scope 与 target。 */
export function decodeViewChoice(value: string): FileViewChoice {
  if (value.startsWith(TARGET_PREFIX)) {
    return { scope: 'target', target: value.slice(TARGET_PREFIX.length) }
  }
  return { scope: 'space', target: '' }
}

/** 判断单个分支/工作树目标是否可查看文件。 */
export function branchFilesViewable(branch: BranchStatus): { viewable: boolean; reason?: string } {
  if (branch.problem) return { viewable: false, reason: branch.problem }
  if (branch.checkedOut) {
    if (!branch.worktree) return { viewable: false, reason: '工作树路径缺失' }
    return { viewable: true }
  }
  if (!branch.head) return { viewable: false, reason: '该分支尚无提交，无法读取 Git 快照' }
  return { viewable: true }
}

/** 根据空间状态构造全部视图选项：根目录在前，其后为全部已检出工作树与未检出本地分支。 */
export function buildViewOptions(status: Status | undefined): FileViewOption[] {
  const rootTitle = spaceRootLabel(status?.kind)
  const options: FileViewOption[] = [
    {
      value: encodeViewChoice('space', ''),
      scope: 'space',
      target: '',
      label: `${rootTitle}（磁盘实时）`,
      source: 'disk',
      viewable: true,
    },
  ]

  for (const branch of status?.branches ?? []) {
    const check = branchFilesViewable(branch)
    const source: FileSourceKind = branch.checkedOut ? 'disk' : 'git'
    const tags: string[] = []
    if (branch.main) tags.push('主分支')
    if (branch.detached) tags.push('分离头指针')
    tags.push(source === 'disk' ? '磁盘实时' : 'Git 快照')
    const suffix = check.viewable ? '' : ' · 不可查看'
    options.push({
      value: encodeViewChoice('target', branch.name),
      scope: 'target',
      target: branch.name,
      label: `${branch.name}（${tags.join(' / ')}）${suffix}`,
      source,
      viewable: check.viewable,
      disabledReason: check.reason,
    })
  }
  return options
}

/** 解析当前生效的视图选项；若选中的目标已消失则回退到根目录。 */
export function resolveActiveOption(options: FileViewOption[], choice: FileViewChoice): FileViewOption {
  const wanted = encodeViewChoice(choice.scope, choice.target)
  return options.find(item => item.value === wanted) ?? options[0]
}

/** 把已展开的多层目录树拍平成有序的可渲染节点列表。 */
export function flattenTree(
  rootEntries: FileEntry[],
  rootHiddenCount: number,
  expanded: ReadonlySet<string>,
  subDirs: ReadonlyMap<string, DirectoryState>,
  includeIgnored: boolean,
): FlatTreeNode[] {
  const out: FlatTreeNode[] = []

  const appendEntries = (entries: FileEntry[], depth: number, hiddenCount: number, dirPath: string): void => {
    for (const entry of entries) {
      const isDir = entry.kind === 'dir'
      const isOpen = isDir && expanded.has(entry.path)
      const childState = isOpen ? subDirs.get(entry.path) : undefined
      out.push({
        kind: 'entry',
        key: `entry:${entry.path}`,
        depth,
        entry,
        expanded: isOpen,
        loading: Boolean(childState?.loading),
      })
      if (isOpen) {
        appendExpandedChildren(entry.path, depth + 1, childState)
      }
    }
    if (!includeIgnored && hiddenCount > 0) {
      out.push({ kind: 'folded', key: `folded:${dirPath}`, depth, dirPath, count: hiddenCount })
    }
  }

  const appendExpandedChildren = (dirPath: string, depth: number, state: DirectoryState | undefined): void => {
    if (!state || state.loading) {
      out.push({ kind: 'loading', key: `loading:${dirPath}`, depth, dirPath })
      return
    }
    if (state.error) {
      out.push({ kind: 'error', key: `error:${dirPath}`, depth, dirPath, message: state.error })
      return
    }
    if (state.entries.length === 0 && (includeIgnored || state.hiddenIgnoredCount === 0)) {
      out.push({ kind: 'empty', key: `empty:${dirPath}`, depth, dirPath })
      return
    }
    appendEntries(state.entries, depth, state.hiddenIgnoredCount, dirPath)
  }

  appendEntries(rootEntries, 0, rootHiddenCount, '')
  return out
}

/** 把以 / 分隔的相对路径切分为面包屑段。 */
export function breadcrumbSegments(relPath: string): BreadcrumbSegment[] {
  if (!relPath) return []
  const parts = relPath.split('/').filter(Boolean)
  return parts.map((label, index) => ({
    label,
    path: parts.slice(0, index + 1).join('/'),
    isLast: index === parts.length - 1,
  }))
}

/** 格式化文件字节数（B / KB / MB）。 */
export function formatBytes(bytes: number | undefined): string {
  if (bytes === undefined || bytes < 0 || !Number.isFinite(bytes)) return '—'
  if (bytes < 1024) return `${Math.round(bytes)} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

/** 把文本正文按行拆分供行号预览器使用；空字符串返回空数组，末尾单个换行不制造额外空行。 */
export function splitTextLines(text: string): string[] {
  if (text === '') return []
  const normalized = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  const trimmed = normalized.endsWith('\n') ? normalized.slice(0, -1) : normalized
  return trimmed.split('\n')
}
