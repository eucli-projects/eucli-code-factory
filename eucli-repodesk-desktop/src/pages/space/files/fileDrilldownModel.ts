import { breadcrumbSegments } from './fileTreeModel.ts'

export type FileBrowseMode = 'tree' | 'drilldown'

export type DrilldownNavState = {
  /** 当前所在目录相对路径；空字符串代表当前视图根目录。 */
  currentDir: string
  /** 后退历史栈（访问顺序，与祖先层级路径完全解耦）。 */
  back: string[]
  /** 前进历史栈。 */
  forward: string[]
}

export type DrilldownTrailItem = {
  path: string
  label: string
  isCurrent: boolean
}

const MAX_HISTORY = 128
const BROWSE_MODE_STORAGE_KEY = 'eucli-repodesk.files.browseMode'

/** 规范化相对目录路径：去掉首尾斜杠与多余重复斜杠。 */
export function normalizeDirPath(raw: string): string {
  return raw
    .replace(/\\/g, '/')
    .split('/')
    .filter(Boolean)
    .join('/')
}

/** 构造位于根目录的初始层级导航状态。 */
export function createDrilldownNav(initialDir = ''): DrilldownNavState {
  return { currentDir: normalizeDirPath(initialDir), back: [], forward: [] }
}

function pushHistory(stack: readonly string[], entry: string): string[] {
  const next = stack.slice()
  if (next.length === 0 || next[next.length - 1] !== entry) {
    next.push(entry)
  }
  if (next.length > MAX_HISTORY) {
    next.splice(0, next.length - MAX_HISTORY)
  }
  return next
}

/**
 * 导航到目标目录（涵盖点击子文件夹下钻、顶部下拉面包屑跳回祖先目录等全部跳转）：
 * 把离开前所在位置压入 back 栈并清空 forward 栈，且绝不污染祖先路径计算。
 */
export function navigateDrilldown(state: DrilldownNavState, dirPath: string): DrilldownNavState {
  const target = normalizeDirPath(dirPath)
  if (target === state.currentDir) return state
  return {
    currentDir: target,
    back: pushHistory(state.back, state.currentDir),
    forward: [],
  }
}

/** 后退到访问历史上最近一处目录。 */
export function goBackDrilldown(state: DrilldownNavState): DrilldownNavState {
  if (state.back.length === 0) return state
  const back = state.back.slice()
  const prev = back.pop() ?? ''
  return {
    currentDir: prev,
    back,
    forward: pushHistory(state.forward, state.currentDir),
  }
}

/** 前进到回程上最近一处目录。 */
export function goForwardDrilldown(state: DrilldownNavState): DrilldownNavState {
  if (state.forward.length === 0) return state
  const forward = state.forward.slice()
  const next = forward.pop() ?? ''
  return {
    currentDir: next,
    back: pushHistory(state.back, state.currentDir),
    forward,
  }
}

/**
 * 顶部路径下拉菜单消费的真实祖先层级列表（从根到当前目录），
 * 仅由 currentDir 的父子层级派生，绝不混入前进/后退访问历史。
 */
export function drilldownTrail(currentDir: string, rootLabel: string): DrilldownTrailItem[] {
  const normalized = normalizeDirPath(currentDir)
  const items: DrilldownTrailItem[] = [
    { path: '', label: rootLabel, isCurrent: normalized === '' },
  ]
  for (const seg of breadcrumbSegments(normalized)) {
    items.push({ path: seg.path, label: seg.label, isCurrent: seg.isLast })
  }
  return items
}

/** 当前所在目录在下拉触发按钮上显示的简短标题。 */
export function currentDirLabel(currentDir: string, rootLabel: string): string {
  const normalized = normalizeDirPath(currentDir)
  if (!normalized) return rootLabel
  const parts = normalized.split('/')
  return parts[parts.length - 1] ?? rootLabel
}

/** 提取文件路径所在的父目录路径（根目录下的文件返回 ''）。 */
export function parentDirOf(relPath: string): string {
  const normalized = normalizeDirPath(relPath)
  const idx = normalized.lastIndexOf('/')
  return idx > 0 ? normalized.slice(0, idx) : ''
}

/** 读旧写新式宽容解析文件浏览模式偏好，未知值回落为树状模式。 */
export function parseFileBrowseMode(raw: string | null | undefined): FileBrowseMode {
  return raw === 'drilldown' ? 'drilldown' : 'tree'
}

export function loadFileBrowseMode(): FileBrowseMode {
  try {
    return parseFileBrowseMode(window.localStorage.getItem(BROWSE_MODE_STORAGE_KEY))
  } catch {
    return 'tree'
  }
}

export function saveFileBrowseMode(mode: FileBrowseMode): void {
  try {
    window.localStorage.setItem(BROWSE_MODE_STORAGE_KEY, mode)
  } catch {
    /* 浏览器隐私模式等受限环境下静默忽略本地偏好写入 */
  }
}
