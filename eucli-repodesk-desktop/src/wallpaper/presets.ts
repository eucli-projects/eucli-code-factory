// 内置壁纸预设源：零外链、轻量 SVG 矢量场景，开箱即可体验多预设切换与拖拽缩放取景；
// 用户也可在设置页上传任意本地图片作为新预设（持久化到数据目录 wallpapers/）。

export type BuiltinWallpaperAsset = {
  id: string
  name: string
  svg: string
}

function encodeSvgDataUrl(svg: string): string {
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg.trim())}`
}

export const BUILTIN_WALLPAPER_ASSETS: ReadonlyArray<BuiltinWallpaperAsset> = [
  {
    id: 'builtin-misty-peaks',
    name: '晨雾山峦',
    svg: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 1000" preserveAspectRatio="xMidYMid slice">
  <defs>
    <linearGradient id="sky" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#dbeafe"/>
      <stop offset="52%" stop-color="#eff6ff"/>
      <stop offset="100%" stop-color="#e0e7ff"/>
    </linearGradient>
    <linearGradient id="ridge1" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#93c5fd" stop-opacity="0.72"/>
      <stop offset="100%" stop-color="#60a5fa" stop-opacity="0.32"/>
    </linearGradient>
    <linearGradient id="ridge2" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#3b82f6" stop-opacity="0.58"/>
      <stop offset="100%" stop-color="#1d4ed8" stop-opacity="0.28"/>
    </linearGradient>
    <linearGradient id="ridge3" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%" stop-color="#1e40af" stop-opacity="0.52"/>
      <stop offset="100%" stop-color="#1e293b" stop-opacity="0.65"/>
    </linearGradient>
  </defs>
  <rect width="1600" height="1000" fill="url(#sky)"/>
  <circle cx="1180" cy="240" r="118" fill="#ffffff" fill-opacity="0.78"/>
  <path d="M0 610 Q240 430 480 540 T980 480 T1600 560 L1600 1000 L0 1000 Z" fill="url(#ridge1)"/>
  <path d="M0 710 Q320 520 660 640 T1240 570 T1600 660 L1600 1000 L0 1000 Z" fill="url(#ridge2)"/>
  <path d="M0 820 Q290 680 610 770 T1220 710 T1600 780 L1600 1000 L0 1000 Z" fill="url(#ridge3)"/>
</svg>`,
  },
  {
    id: 'builtin-aurora-ribbon',
    name: '极光丝带',
    svg: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 1000" preserveAspectRatio="xMidYMid slice">
  <defs>
    <linearGradient id="night" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#0f172a"/>
      <stop offset="55%" stop-color="#1e1b4b"/>
      <stop offset="100%" stop-color="#172554"/>
    </linearGradient>
    <linearGradient id="bandA" x1="0" y1="0" x2="1" y2="0.4">
      <stop offset="0%" stop-color="#34d399" stop-opacity="0.12"/>
      <stop offset="45%" stop-color="#38bdf8" stop-opacity="0.62"/>
      <stop offset="85%" stop-color="#a78bfa" stop-opacity="0.52"/>
      <stop offset="100%" stop-color="#f472b6" stop-opacity="0.16"/>
    </linearGradient>
    <linearGradient id="bandB" x1="0" y1="0.2" x2="1" y2="0.8">
      <stop offset="0%" stop-color="#60a5fa" stop-opacity="0.15"/>
      <stop offset="50%" stop-color="#2dd4bf" stop-opacity="0.45"/>
      <stop offset="100%" stop-color="#818cf8" stop-opacity="0.18"/>
    </linearGradient>
  </defs>
  <rect width="1600" height="1000" fill="url(#night)"/>
  <path d="M-80 420 C240 210 560 560 920 320 C1200 140 1400 280 1680 180 L1680 460 C1380 560 1120 390 860 560 C520 760 220 480 -80 650 Z" fill="url(#bandA)"/>
  <path d="M-60 660 C310 470 640 770 1040 530 C1300 380 1460 520 1660 440 L1660 760 C1380 860 1100 680 780 840 C440 990 180 780 -60 890 Z" fill="url(#bandB)"/>
  <circle cx="310" cy="180" r="3" fill="#ffffff" fill-opacity="0.72"/>
  <circle cx="670" cy="130" r="2.5" fill="#ffffff" fill-opacity="0.65"/>
  <circle cx="1140" cy="160" r="3.5" fill="#ffffff" fill-opacity="0.76"/>
  <circle cx="1390" cy="240" r="2.2" fill="#ffffff" fill-opacity="0.55"/>
</svg>`,
  },
  {
    id: 'builtin-warm-paper',
    name: '暖纸几何',
    svg: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1600 1000" preserveAspectRatio="xMidYMid slice">
  <defs>
    <linearGradient id="paper" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#fef3c7"/>
      <stop offset="48%" stop-color="#fff7ed"/>
      <stop offset="100%" stop-color="#fce7f3"/>
    </linearGradient>
    <linearGradient id="orbA" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#f59e0b" stop-opacity="0.34"/>
      <stop offset="100%" stop-color="#fb7185" stop-opacity="0.18"/>
    </linearGradient>
    <linearGradient id="orbB" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#34d399" stop-opacity="0.26"/>
      <stop offset="100%" stop-color="#60a5fa" stop-opacity="0.16"/>
    </linearGradient>
  </defs>
  <rect width="1600" height="1000" fill="url(#paper)"/>
  <circle cx="420" cy="340" r="320" fill="url(#orbA)"/>
  <circle cx="1220" cy="640" r="360" fill="url(#orbB)"/>
  <path d="M0 780 Q460 630 880 740 T1600 680 L1600 1000 L0 1000 Z" fill="#d97706" fill-opacity="0.12"/>
  <rect x="640" y="160" width="420" height="420" rx="84" transform="rotate(14 850 370)" fill="#ffffff" fill-opacity="0.42"/>
</svg>`,
  },
]

const BUILTIN_DATA_URLS = new Map<string, string>(
  BUILTIN_WALLPAPER_ASSETS.map(asset => [asset.id, encodeSvgDataUrl(asset.svg)]),
)

export function resolveBuiltinWallpaperSrc(builtinId: string | undefined): string {
  if (!builtinId) return ''
  return BUILTIN_DATA_URLS.get(builtinId) ?? ''
}

export function isBuiltinWallpaperId(id: string | undefined): boolean {
  return Boolean(id && BUILTIN_DATA_URLS.has(id))
}
