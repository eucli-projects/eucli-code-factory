import {
  DEFAULT_OVERVIEW_PREFS,
  type OverviewPrefs,
  parseOverviewPrefs,
  serializeOverviewPrefs,
} from './overviewModel.ts'

const STORAGE_KEY = 'eucli-repodesk.overview-prefs.v1'

export function loadOverviewPrefs(): OverviewPrefs {
  try {
    return parseOverviewPrefs(globalThis.localStorage?.getItem(STORAGE_KEY) ?? null)
  } catch {
    return { ...DEFAULT_OVERVIEW_PREFS }
  }
}

export function saveOverviewPrefs(prefs: OverviewPrefs): void {
  try {
    globalThis.localStorage?.setItem(STORAGE_KEY, serializeOverviewPrefs(prefs))
  } catch {
    // 浏览器隐私模式或禁用存储时忽略本地偏好写入失败。
  }
}
