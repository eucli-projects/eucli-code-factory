import * as React from 'react'
import type { Call } from '../api/methods.ts'
import { WALLPAPER_MAX_EDGE, type WallpaperPreset } from './model.ts'
import { resolveBuiltinWallpaperSrc } from './presets.ts'

// 外部壁纸图片缓存（零 useEffect）：按 relPath 缓存不可变 dataUrl，
// 组件经 useSyncExternalStore 订阅即可同步响应加载与更新。
const cache = new Map<string, string>()
const pending = new Map<string, Promise<string>>()
const listeners = new Set<() => void>()

function emit(): void {
  listeners.forEach(notify => notify())
}

function subscribe(notify: () => void): () => void {
  listeners.add(notify)
  return () => {
    listeners.delete(notify)
  }
}

export function setCachedWallpaperImage(relPath: string, dataUrl: string): void {
  const key = relPath.trim()
  if (!key || !dataUrl.startsWith('data:image/')) return
  if (cache.get(key) === dataUrl) return
  cache.set(key, dataUrl)
  emit()
}

export function clearCachedWallpaperImage(relPath?: string): void {
  if (!relPath) {
    if (cache.size === 0) return
    cache.clear()
    emit()
    return
  }
  if (cache.delete(relPath.trim())) emit()
}

export function loadWallpaperImage(call: Call | null, relPath: string): Promise<string> {
  const key = relPath.trim()
  if (!key || !call) return Promise.resolve('')
  const hit = cache.get(key)
  if (hit) return Promise.resolve(hit)
  const inflight = pending.get(key)
  if (inflight) return inflight

  const task = call('wallpaper.read', { relPath: key })
    .then(result => {
      const src =
        typeof result?.dataUrl === 'string' && result.dataUrl.startsWith('data:image/')
          ? result.dataUrl
          : ''
      if (src) {
        cache.set(key, src)
        emit()
      }
      return src
    })
    .catch(() => '')
    .finally(() => {
      pending.delete(key)
    })

  pending.set(key, task)
  return task
}

export function preloadWallpaperPresets(
  call: Call | null,
  presets: ReadonlyArray<WallpaperPreset>,
): void {
  if (!call) return
  for (const preset of presets) {
    if (preset.kind === 'file' && preset.relPath) {
      void loadWallpaperImage(call, preset.relPath)
    }
  }
}

export function useWallpaperSrc(preset: WallpaperPreset | null | undefined): string {
  const relPath = preset?.kind === 'file' ? (preset.relPath ?? '').trim() : ''
  const cachedFileSrc = React.useSyncExternalStore(
    subscribe,
    () => (relPath ? (cache.get(relPath) ?? '') : ''),
  )
  if (!preset) return ''
  if (preset.kind === 'builtin') {
    return resolveBuiltinWallpaperSrc(preset.builtinId)
  }
  return cachedFileSrc
}

function readFileAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result ?? ''))
    reader.onerror = () => reject(new Error('读取图片文件失败'))
    reader.readAsDataURL(file)
  })
}

function canvasToDataUrl(canvas: HTMLCanvasElement, mime: string, quality: number): string {
  try {
    return canvas.toDataURL(mime, quality)
  } catch {
    return ''
  }
}

/** 壁纸统一压到最长边 2560，优先 webp，再退 jpeg。 */
export async function compressWallpaperFile(
  file: File,
): Promise<{ dataUrl: string; ext: 'webp' | 'jpg' } | null> {
  const source = await readFileAsDataUrl(file)
  if (!source.startsWith('data:image/')) return null
  return compressWallpaperDataUrl(source)
}

export function compressWallpaperDataUrl(
  source: string,
): Promise<{ dataUrl: string; ext: 'webp' | 'jpg' } | null> {
  return new Promise(resolve => {
    if (!source.startsWith('data:image/')) {
      resolve(null)
      return
    }
    const img = new Image()
    img.decoding = 'async'
    img.onload = () => {
      try {
        const width = img.naturalWidth
        const height = img.naturalHeight
        if (!width || !height) {
          resolve(null)
          return
        }
        const scale = Math.min(1, WALLPAPER_MAX_EDGE / Math.max(width, height))
        const targetW = Math.max(1, Math.round(width * scale))
        const targetH = Math.max(1, Math.round(height * scale))
        const canvas = document.createElement('canvas')
        canvas.width = targetW
        canvas.height = targetH
        const ctx = canvas.getContext('2d')
        if (!ctx) {
          resolve(null)
          return
        }
        ctx.clearRect(0, 0, targetW, targetH)
        ctx.drawImage(img, 0, 0, targetW, targetH)

        const webp = canvasToDataUrl(canvas, 'image/webp', 0.86)
        if (webp.startsWith('data:image/webp')) {
          resolve({ dataUrl: webp, ext: 'webp' })
          return
        }
        const jpeg = canvasToDataUrl(canvas, 'image/jpeg', 0.88)
        if (jpeg.startsWith('data:image/jpeg')) {
          resolve({ dataUrl: jpeg, ext: 'jpg' })
          return
        }
        resolve(null)
      } catch {
        resolve(null)
      }
    }
    img.onerror = () => resolve(null)
    img.src = source
  })
}
