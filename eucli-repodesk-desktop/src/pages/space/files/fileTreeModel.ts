import type { BranchStatus, FileEntry, FileScope, FileSourceKind, RepoStatus, Status } from '../../../api/types.ts'
import { spaceRootLabel } from '../../../format.ts'
import type { SelectOption, SelectOptionBadge, SelectSection } from '../../../ui/selectModel.ts'

export type FileViewChoice = {
  scope: FileScope
  repo: string
  target: string
}

export type FileViewOption = {
  value: string
  scope: FileScope
  repo: string
  repoName?: string
  target: string
  label: string
  source: FileSourceKind
  viewable: boolean
  disabledReason?: string
  main?: boolean
  detached?: boolean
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

export type BreadcrumbSegment = {
  label: string
  path: string
  isLast: boolean
}

const TARGET_PREFIX = 'target:'
const REPO_TARGET_SEP = '\u0000'

/** 把 scope、子仓库 ID 与 target 编码为下拉框的唯一 value。 */
export function encodeViewChoice(scope: FileScope, repo: string, target: string): string {
  return scope === 'space' ? 'space' : `${TARGET_PREFIX}${repo}${REPO_TARGET_SEP}${target}`
}

/** 把下拉框 value 解码回 scope、子仓库 ID 与 target。 */
export function decodeViewChoice(value: string): FileViewChoice {
  if (value.startsWith(TARGET_PREFIX)) {
    const rest = value.slice(TARGET_PREFIX.length)
    const sep = rest.indexOf(REPO_TARGET_SEP)
    if (sep >= 0) {
      return { scope: 'target', repo: rest.slice(0, sep), target: rest.slice(sep + 1) }
    }
    return { scope: 'target', repo: '', target: rest }
  }
  return { scope: 'space', repo: '', target: '' }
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

function resolveStatusRepos(status: Status | undefined): RepoStatus[] {
  if (!status) return []
  if (status.repos.length > 0) return status.repos
  if (status.branches.length > 0) {
    return [
      {
        id: '',
        name: '',
        root: status.repoRoot ?? status.root,
        mainBranch: status.mainBranch,
        mainCommit: status.mainCommit,
        branches: status.branches,
        problems: status.problems,
      },
    ]
  }
  return []
}

/** 根据目录状态构造全部视图选项：根目录在前，其后按发现的子仓库列出全部工作树与未检出本地分支。 */
export function buildViewOptions(status: Status | undefined): FileViewOption[] {
  const rootTitle = spaceRootLabel(status?.kind)
  const options: FileViewOption[] = [
    {
      value: encodeViewChoice('space', '', ''),
      scope: 'space',
      repo: '',
      target: '',
      label: `${rootTitle}（磁盘实时）`,
      source: 'disk',
      viewable: true,
    },
  ]

  const repos = resolveStatusRepos(status)
  const multi = repos.length > 1
  for (const repo of repos) {
    for (const branch of repo.branches) {
      const check = branchFilesViewable(branch)
      const source: FileSourceKind = branch.checkedOut ? 'disk' : 'git'
      const tags: string[] = []
      if (branch.main) tags.push('主分支')
      if (branch.detached) tags.push('分离头指针')
      tags.push(source === 'disk' ? '磁盘实时' : 'Git 快照')
      const suffix = check.viewable ? '' : ' · 不可查看'
      options.push({
        value: encodeViewChoice('target', repo.id, branch.name),
        scope: 'target',
        repo: repo.id,
        repoName: multi ? repo.name : undefined,
        target: branch.name,
        label: `${branch.name}（${tags.join(' / ')}）${suffix}`,
        source,
        viewable: check.viewable,
        disabledReason: check.reason,
        main: branch.main,
        detached: branch.detached,
      })
    }
  }
  return options
}

/** 把文件视图选项列表转换为自定义下拉的分段结构（多仓库时按子仓库分组，附柔和状态徽标）。 */
export function buildFileViewSelectSections(
  options: readonly FileViewOption[],
  rootLabel: string,
  multiRepo: boolean,
): SelectSection[] {
  const toSelectOption = (option: FileViewOption): SelectOption => {
    const badges: SelectOptionBadge[] = []
    if (option.scope === 'space') {
      badges.push({ text: '磁盘实时', tone: 'accent' })
      return { value: option.value, label: rootLabel, badges, title: option.label }
    }
    if (option.main) badges.push({ text: '主分支', tone: 'accent' })
    if (option.detached) badges.push({ text: '分离头指针', tone: 'warn' })
    badges.push({
      text: option.source === 'disk' ? '磁盘实时' : 'Git 快照',
      tone: option.source === 'disk' ? 'neutral' : 'neutral',
    })
    if (!option.viewable) badges.push({ text: '不可查看', tone: 'danger' })
    return {
      value: option.value,
      label: option.target,
      badges,
      title: option.disabledReason ? `${option.label} · ${option.disabledReason}` : option.label,
    }
  }

  if (!multiRepo) {
    return [{ id: 'views', options: options.map(toSelectOption) }]
  }

  const sections: SelectSection[] = []
  const rootOptions = options.filter(option => option.scope === 'space').map(toSelectOption)
  if (rootOptions.length > 0) sections.push({ id: 'space-root', options: rootOptions })

  const byRepo = new Map<string, { id: string; label: string; options: SelectOption[] }>()
  for (const option of options) {
    if (option.scope !== 'target') continue
    let group = byRepo.get(option.repo)
    if (!group) {
      group = { id: option.repo, label: option.repoName ?? option.repo, options: [] }
      byRepo.set(option.repo, group)
      sections.push(group)
    }
    group.options.push(toSelectOption(option))
  }
  return sections
}

/** 解析当前生效的视图选项；若选中的目标已消失则回退到根目录。 */
export function resolveActiveOption(options: FileViewOption[], choice: FileViewChoice): FileViewOption {
  const wanted = encodeViewChoice(choice.scope, choice.repo, choice.target)
  const exact = options.find(item => item.value === wanted)
  if (exact) return exact
  if (choice.scope === 'target' && choice.repo === '') {
    const byTarget = options.find(item => item.scope === 'target' && item.target === choice.target)
    if (byTarget) return byTarget
  }
  return options[0]
}

/** 把已展开的多层目录树拍平成有序的可渲染节点列表（忽略目录仅由侧边栏开关统一控制，不在树内插入折叠提示行）。 */
export function flattenTree(
  rootEntries: FileEntry[],
  expanded: ReadonlySet<string>,
  subDirs: ReadonlyMap<string, DirectoryState>,
): FlatTreeNode[] {
  const out: FlatTreeNode[] = []

  const appendEntries = (entries: FileEntry[], depth: number): void => {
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
    if (state.entries.length === 0) {
      out.push({ kind: 'empty', key: `empty:${dirPath}`, depth, dirPath })
      return
    }
    appendEntries(state.entries, depth)
  }

  appendEntries(rootEntries, 0)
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
