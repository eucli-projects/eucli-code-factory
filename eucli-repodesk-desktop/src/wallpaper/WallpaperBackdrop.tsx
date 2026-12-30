import { useWallpaperSrc } from './imageStore.ts'
import { resolveActiveWallpaper, wallpaperVeilAlpha, type WallpaperSettings } from './model.ts'

export function WallpaperBackdrop({ settings }: { settings: WallpaperSettings }): JSX.Element | null {
  const active = resolveActiveWallpaper(settings)
  const src = useWallpaperSrc(active)
  if (!active || !src) return null

  const veilPercent = Math.round(
    Math.max(1, wallpaperVeilAlpha(settings.surface.veilOpacity, settings.surface.veilBlur) * 100),
  )
  const blurPx = settings.surface.veilBlur

  return (
    <div
      className="cc-wallpaper-backdrop"
      data-wallpaper-layer="true"
      data-wallpaper-id={active.id}
      aria-hidden="true"
    >
      <img
        className="cc-wallpaper-image"
        src={src}
        alt=""
        draggable={false}
        style={{
          objectPosition: `${active.view.x}% ${active.view.y}%`,
          transform: `scale(${active.view.scale * 1.05})`,
          transformOrigin: `${active.view.x}% ${active.view.y}%`,
        }}
      />
      <div
        className="cc-wallpaper-veil"
        style={{
          backgroundColor: `color-mix(in srgb, var(--cc-canvas) ${veilPercent}%, transparent)`,
          backdropFilter: blurPx > 0 ? `blur(${blurPx}px)` : 'none',
          WebkitBackdropFilter: blurPx > 0 ? `blur(${blurPx}px)` : 'none',
        }}
      />
    </div>
  )
}
