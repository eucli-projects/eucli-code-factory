import * as React from 'react'
import { buildRootThemeCss } from './derive.ts'
import type { ColorThemeMode, ColorThemePreset } from './presets.ts'

export const ThemeModeContext = React.createContext<ColorThemeMode>('light')

/** 读取当前生效主题的明暗模式，供代码块 / Diff 渲染器实时同步。 */
export function useThemeMode(): ColorThemeMode {
  return React.useContext(ThemeModeContext)
}

/** 通过受控 <style> 同步将激活预设写入 :root，零 useEffect、零闪烁，并覆盖主窗口与 Portal 弹窗。 */
export function ThemeStyle({ preset }: { preset: Pick<ColorThemePreset, 'id' | 'mode' | 'baseColors'> }): JSX.Element {
  return (
    <style data-theme-style={preset.id} data-theme-mode={preset.mode}>
      {buildRootThemeCss(preset)}
    </style>
  )
}
