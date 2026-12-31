export type MediaKind = 'image' | 'video'

export type MediaFileInfo = {
  kind: MediaKind
  ext: string
  isSvg: boolean
}

const IMAGE_EXTENSIONS = new Set([
  'png',
  'jpg',
  'jpeg',
  'webp',
  'gif',
  'bmp',
  'ico',
  'avif',
  'svg',
])

const VIDEO_EXTENSIONS = new Set([
  'mp4',
  'm4v',
  'webm',
  'mov',
  'ogg',
  'ogv',
  'mkv',
])

/** 依据文件扩展名识别可内联预览的图片或视频；其余文件返回 null。 */
export function classifyMediaFile(filePath: string): MediaFileInfo | null {
  const base = filePath.split('/').pop() ?? ''
  const dot = base.lastIndexOf('.')
  if (dot <= 0 || dot === base.length - 1) return null
  const ext = base.slice(dot + 1).toLowerCase()
  if (IMAGE_EXTENSIONS.has(ext)) {
    return { kind: 'image', ext, isSvg: ext === 'svg' }
  }
  if (VIDEO_EXTENSIONS.has(ext)) {
    return { kind: 'video', ext, isSvg: false }
  }
  return null
}

/** 格式化视频时长（秒）为 MM:SS 或 H:MM:SS。 */
export function formatMediaDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return ''
  const total = Math.floor(seconds)
  const hrs = Math.floor(total / 3600)
  const mins = Math.floor((total % 3600) / 60)
  const secs = total % 60
  const mm = String(mins).padStart(2, '0')
  const ss = String(secs).padStart(2, '0')
  return hrs > 0 ? `${hrs}:${mm}:${ss}` : `${mm}:${ss}`
}
