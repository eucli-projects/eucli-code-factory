// 颜色主题预设唯一事实源：与 FastWindow 模板应用完全对齐。
// 全应用所有视觉层级（画布、卡片表面、代码表面、控件、边框、滚动条、Toast、壁纸白纱）均由这 10 个基础色自动派生。

export type ColorThemeMode = 'light' | 'dark'

export type BaseColors = {
  background: string
  surface: string
  surfaceCode: string
  primary: string
  secondary: string
  text: string
  border: string
  success: string
  warning: string
  danger: string
}

export type ColorThemePreset = {
  id: string
  name: string
  description: string
  mode: ColorThemeMode
  baseColors: BaseColors
}

export const BASE_COLOR_KEYS: ReadonlyArray<keyof BaseColors> = [
  'background',
  'surface',
  'surfaceCode',
  'primary',
  'secondary',
  'text',
  'border',
  'success',
  'warning',
  'danger',
]

export const BASE_COLOR_LABELS: Record<keyof BaseColors, string> = {
  background: '应用底色',
  surface: '卡片表面',
  surfaceCode: '代码表面',
  primary: '主强调色',
  secondary: '次强调色',
  text: '主文字色',
  border: '边框色',
  success: '成功状态',
  warning: '警告状态',
  danger: '危险状态',
}

export const COLOR_THEME_BUILTIN_PRESETS: ReadonlyArray<ColorThemePreset> = [
  // ---- 浅色主题（9 套） ----
  {
    id: 'rose-pine-dawn',
    name: '玫瑰晨雾',
    description: '默认浅色工作台（Rose Pine Dawn），暖米色底配青灰与紫调，低眩光、读起来更柔软。',
    mode: 'light',
    baseColors: {
      background: '#faf4ed',
      surface: '#fffaf3',
      surfaceCode: '#f2e9e1',
      primary: '#286983',
      secondary: '#907aa9',
      text: '#575279',
      border: 'rgba(87, 82, 121, 0)',
      success: '#56949f',
      warning: '#ea9d34',
      danger: '#b4637a',
    },
  },
  {
    id: 'misty-blue',
    name: '晨雾蓝',
    description: '清透克制的冷蓝浅色工作台，适合长时间阅读与日常操作。',
    mode: 'light',
    baseColors: {
      background: '#f6f8fb',
      surface: '#ffffff',
      surfaceCode: '#eef3f8',
      primary: '#1976d2',
      secondary: '#4f46e5',
      text: '#111827',
      border: 'rgba(15, 23, 42, 0)',
      success: '#2e7d32',
      warning: '#ed6c02',
      danger: '#d32f2f',
    },
  },
  {
    id: 'catppuccin-latte',
    name: '奶油拿铁',
    description: '柔和粉蓝浅色（Catppuccin Latte），适合白天长时间使用。',
    mode: 'light',
    baseColors: {
      background: '#eff1f5',
      surface: '#f9fafc',
      surfaceCode: '#e6e9ef',
      primary: '#1e66f5',
      secondary: '#8839ef',
      text: '#4c4f69',
      border: 'rgba(76, 79, 105, 0)',
      success: '#40a02b',
      warning: '#df8e1d',
      danger: '#d20f39',
    },
  },
  {
    id: 'solarized-paper',
    name: '日光羊皮纸',
    description: '暖纸底配青蓝点缀（Solarized），柔和低对比阅读感。',
    mode: 'light',
    baseColors: {
      background: '#fdf6e3',
      surface: '#fffbea',
      surfaceCode: '#eee8d5',
      primary: '#0b6fa4',
      secondary: '#2aa198',
      text: '#073642',
      border: 'rgba(7, 54, 66, 0)',
      success: '#859900',
      warning: '#b58900',
      danger: '#dc322f',
    },
  },
  {
    id: 'radix-graphite',
    name: '石墨鸢尾',
    description: '现代中性灰底配鸢尾蓝紫（Radix Colors），干净利落的产品感。',
    mode: 'light',
    baseColors: {
      background: '#f9f9fb',
      surface: '#ffffff',
      surfaceCode: '#f0f0f3',
      primary: '#3e63dd',
      secondary: '#8e4ec6',
      text: '#1c2024',
      border: 'rgba(28, 32, 36, 0)',
      success: '#30a46c',
      warning: '#e59300',
      danger: '#e5484d',
    },
  },
  {
    id: 'moss-green',
    name: '苔林绿',
    description: '自然低饱和绿色工作台，强调安静、护眼与稳定阅读体验。',
    mode: 'light',
    baseColors: {
      background: '#edf7ef',
      surface: '#fbfff7',
      surfaceCode: '#e5f2e9',
      primary: '#3f7a53',
      secondary: '#0f766e',
      text: '#17351f',
      border: 'rgba(23, 53, 31, 0)',
      success: '#16a34a',
      warning: '#ca8a04',
      danger: '#dc2626',
    },
  },
  {
    id: 'parchment-scroll',
    name: '羊皮纸',
    description: '温暖柔和的纸张色调，降低冷白刺眼感，适合写作与笔记。',
    mode: 'light',
    baseColors: {
      background: '#f3ead7',
      surface: '#fff9ec',
      surfaceCode: '#eee2c7',
      primary: '#9a6b3d',
      secondary: '#a16207',
      text: '#3f2f1c',
      border: 'rgba(63, 47, 28, 0)',
      success: '#15803d',
      warning: '#b45309',
      danger: '#b91c1c',
    },
  },
  {
    id: 'wisteria-purple',
    name: '紫藤雾',
    description: '轻盈清透的淡紫层级，兼顾辨识度与柔和视觉层次。',
    mode: 'light',
    baseColors: {
      background: '#f3efff',
      surface: '#fcfaff',
      surfaceCode: '#eae2fa',
      primary: '#7c5cbf',
      secondary: '#9333ea',
      text: '#2e214f',
      border: 'rgba(46, 33, 79, 0)',
      success: '#16a34a',
      warning: '#d97706',
      danger: '#dc2626',
    },
  },
  {
    id: 'peach-pink',
    name: '蜜桃粉',
    description: '明快柔和的暖粉工作台，轻松亲和且层次分明。',
    mode: 'light',
    baseColors: {
      background: '#fff1f2',
      surface: '#fffaf7',
      surfaceCode: '#fbe6e9',
      primary: '#c25d72',
      secondary: '#ea580c',
      text: '#4a1d2a',
      border: 'rgba(74, 29, 42, 0)',
      success: '#16a34a',
      warning: '#ea580c',
      danger: '#dc2626',
    },
  },

  // ---- 深色主题（8 套） ----
  {
    id: 'sakura-night',
    name: '暮樱墨',
    description: '偏暗的紫樱深色工作台，低眩光、适合夜间与沉浸式工作。',
    mode: 'dark',
    baseColors: {
      background: '#11101b',
      surface: '#1c1828',
      surfaceCode: '#262036',
      primary: '#d48ab0',
      secondary: '#a78bfa',
      text: '#f5f3f7',
      border: 'rgba(245, 243, 247, 0)',
      success: '#34d399',
      warning: '#fbbf24',
      danger: '#fb7185',
    },
  },
  {
    id: 'midnight-slate',
    name: '深夜蓝墨',
    description: '沉稳冷峻的蓝灰深色主题，高对比度且信息层级清晰。',
    mode: 'dark',
    baseColors: {
      background: '#0f172a',
      surface: '#162033',
      surfaceCode: '#1e293b',
      primary: '#60a5fa',
      secondary: '#38bdf8',
      text: '#f1f5f9',
      border: 'rgba(241, 245, 249, 0)',
      success: '#34d399',
      warning: '#f59e0b',
      danger: '#f87171',
    },
  },
  {
    id: 'nord-night',
    name: '极夜冰蓝',
    description: '冷静暗色与冰蓝点缀（Nord），夜间阅读不刺眼。',
    mode: 'dark',
    baseColors: {
      background: '#2e3440',
      surface: '#3b4252',
      surfaceCode: '#434c5e',
      primary: '#88c0d0',
      secondary: '#8fbcbb',
      text: '#eceff4',
      border: 'rgba(236, 239, 244, 0)',
      success: '#a3be8c',
      warning: '#ebcb8b',
      danger: '#bf616a',
    },
  },
  {
    id: 'catppuccin-mocha',
    name: '摩卡夜色',
    description: '低饱和柔和暗色（Catppuccin Mocha），层次温和舒适。',
    mode: 'dark',
    baseColors: {
      background: '#1e1e2e',
      surface: '#313244',
      surfaceCode: '#45475a',
      primary: '#89b4fa',
      secondary: '#cba6f7',
      text: '#cdd6f4',
      border: 'rgba(205, 214, 244, 0)',
      success: '#a6e3a1',
      warning: '#f9e2af',
      danger: '#f38ba8',
    },
  },
  {
    id: 'everforest-moss',
    name: '常青苔影',
    description: '森林绿调暗色（Everforest），温软护眼不沉闷。',
    mode: 'dark',
    baseColors: {
      background: '#2d353b',
      surface: '#343f44',
      surfaceCode: '#3d484d',
      primary: '#a7c080',
      secondary: '#83c092',
      text: '#d3c6aa',
      border: 'rgba(211, 198, 170, 0)',
      success: '#a7c080',
      warning: '#dbbc7f',
      danger: '#e67e80',
    },
  },
  {
    id: 'gruvbox-ember',
    name: '复古琥珀',
    description: '棕黄复古终端质感（Gruvbox Material），厚实温暖。',
    mode: 'dark',
    baseColors: {
      background: '#1d2021',
      surface: '#32302f',
      surfaceCode: '#3c3836',
      primary: '#d79921',
      secondary: '#b8bb26',
      text: '#ebdbb2',
      border: 'rgba(235, 219, 178, 0)',
      success: '#a9b665',
      warning: '#d8a657',
      danger: '#fb4934',
    },
  },
  {
    id: 'dracula-neon',
    name: '德古拉霓虹',
    description: '紫粉高亮霓虹暗色（Dracula），夜间鲜明有戏剧感。',
    mode: 'dark',
    baseColors: {
      background: '#282a36',
      surface: '#343746',
      surfaceCode: '#44475a',
      primary: '#bd93f9',
      secondary: '#ff79c6',
      text: '#f8f8f2',
      border: 'rgba(248, 248, 242, 0)',
      success: '#50fa7b',
      warning: '#f1fa8c',
      danger: '#ff5555',
    },
  },
  {
    id: 'kanagawa-wave',
    name: '神奈川海浪',
    description: '墨蓝海面配金砂点缀（Kanagawa），沉稳克制富有东方韵味。',
    mode: 'dark',
    baseColors: {
      background: '#1f1f28',
      surface: '#2a2a37',
      surfaceCode: '#223249',
      primary: '#7e9cd8',
      secondary: '#e6c384',
      text: '#dcd7ba',
      border: 'rgba(220, 215, 186, 0)',
      success: '#98bb6c',
      warning: '#e6c384',
      danger: '#e46876',
    },
  },
]

export const DEFAULT_COLOR_THEME_PRESET = COLOR_THEME_BUILTIN_PRESETS[0]
export const BUILTIN_COLOR_THEME_IDS = new Set(COLOR_THEME_BUILTIN_PRESETS.map(preset => preset.id))
