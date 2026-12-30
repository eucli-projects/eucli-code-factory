import assert from 'node:assert/strict'
import test from 'node:test'
import {
  DEFAULT_WALLPAPER_VIEW,
  WALLPAPER_MAX_SCALE,
  WALLPAPER_MIN_SCALE,
  applyWallpaperPanDrag,
  applyWallpaperWheelZoom,
  createWallpaperRelPath,
  defaultWallpaperSettings,
  isWallpaperRelPath,
  normalizeWallpaperSettings,
  normalizeWallpaperSurface,
  resolveActiveWallpaper,
  wallpaperVeilAlpha,
  wallpaperViewsEqual,
} from './model.ts'
import { BUILTIN_WALLPAPER_ASSETS, resolveBuiltinWallpaperSrc } from './presets.ts'

void test('默认配置携带内置壁纸预设，且默认关闭以保持纯净工作台首屏', () => {
  const defaults = defaultWallpaperSettings()
  assert.equal(defaults.enabled, false)
  assert.equal(defaults.presets.length, BUILTIN_WALLPAPER_ASSETS.length)
  assert.equal(resolveActiveWallpaper(defaults), null)
  for (const asset of BUILTIN_WALLPAPER_ASSETS) {
    assert.match(resolveBuiltinWallpaperSrc(asset.id), /^data:image\/svg\+xml;charset=utf-8,/)
  }
})

void test('严格校验壁纸相对路径，拦截目录穿越与非法后缀，并保留合法上传与已调视角', () => {
  assert.equal(isWallpaperRelPath(createWallpaperRelPath('abc_123', 'webp')), true)
  assert.equal(isWallpaperRelPath('../secret.png'), false)
  assert.equal(isWallpaperRelPath('wallpapers/bad id.png'), false)
  assert.equal(isWallpaperRelPath('wallpapers/evil.svg'), false)
  assert.equal(isWallpaperRelPath('other/a.png'), false)

  const normalized = normalizeWallpaperSettings({
    enabled: true,
    activeId: 'wp-custom-1',
    presets: [
      {
        id: 'builtin-misty-peaks',
        kind: 'builtin',
        builtinId: 'builtin-misty-peaks',
        view: { x: 25, y: 75, scale: 1.8 },
      },
      {
        id: 'wp-custom-1',
        name: '海边黄昏',
        kind: 'file',
        relPath: 'wallpapers/wp-custom-1.webp',
        view: { x: 40, y: 60, scale: 2.2 },
      },
      {
        id: 'bad-path',
        kind: 'file',
        relPath: '../hack.png',
        view: { x: 50, y: 50, scale: 1 },
      },
    ],
    surface: { veilOpacity: 150, veilBlur: -4, topbarOpacity: 60, topbarBlur: 12 },
  })

  assert.equal(normalized.enabled, true)
  assert.equal(normalized.activeId, 'wp-custom-1')
  assert.equal(normalized.presets.some(item => item.id === 'bad-path'), false)
  const misty = normalized.presets.find(item => item.id === 'builtin-misty-peaks')
  assert.deepEqual(misty?.view, { x: 25, y: 75, scale: 1.8 })
  assert.deepEqual(normalized.surface, { veilOpacity: 96, veilBlur: 0, topbarOpacity: 60, topbarBlur: 12 })
  assert.equal(resolveActiveWallpaper(normalized)?.id, 'wp-custom-1')
})

void test('拖拽平移与滚轮缩放严格夹紧在合法视角区间内', () => {
  const panned = applyWallpaperPanDrag({
    startView: { x: 50, y: 50, scale: 2 },
    deltaX: 100,
    deltaY: -100,
    viewportWidth: 400,
    viewportHeight: 400,
  })
  assert.ok(Math.abs(panned.x - 37.5) < 1e-5)
  assert.ok(Math.abs(panned.y - 62.5) < 1e-5)
  assert.equal(panned.scale, 2)

  const clampedEdge = applyWallpaperPanDrag({
    startView: DEFAULT_WALLPAPER_VIEW,
    deltaX: 9999,
    deltaY: -9999,
    viewportWidth: 400,
    viewportHeight: 400,
  })
  assert.equal(clampedEdge.x, 0)
  assert.equal(clampedEdge.y, 100)

  const zoomedIn = applyWallpaperWheelZoom(DEFAULT_WALLPAPER_VIEW, -800)
  assert.ok(zoomedIn.scale > WALLPAPER_MIN_SCALE)
  assert.ok(zoomedIn.scale <= WALLPAPER_MAX_SCALE)

  const zoomedOut = applyWallpaperWheelZoom(DEFAULT_WALLPAPER_VIEW, 8000)
  assert.equal(zoomedOut.scale, WALLPAPER_MIN_SCALE)
  assert.equal(wallpaperViewsEqual(DEFAULT_WALLPAPER_VIEW, zoomedOut), true)

  assert.equal(wallpaperVeilAlpha(0, 8), 0.01)
  assert.equal(wallpaperVeilAlpha(0, 0), 0)
  assert.equal(normalizeWallpaperSurface(null).veilOpacity, 78)
})
