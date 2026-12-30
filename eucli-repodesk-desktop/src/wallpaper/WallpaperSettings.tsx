import * as React from 'react'
import { useCall } from '../backend/BackendProvider.tsx'
import { Button } from '../ui/Button.tsx'
import { IconClose } from '../ui/Icons.tsx'
import { RangeSlider } from '../ui/RangeSlider.tsx'
import { Switch } from '../ui/Switch.tsx'
import { useToast } from '../ui/Toast.tsx'
import {
  clearCachedWallpaperImage,
  compressWallpaperFile,
  setCachedWallpaperImage,
  useWallpaperSrc,
} from './imageStore.ts'
import {
  DEFAULT_WALLPAPER_VIEW,
  WALLPAPER_TOPBAR_BLUR_MAX,
  WALLPAPER_TOPBAR_BLUR_MIN,
  WALLPAPER_TOPBAR_OPACITY_MAX,
  WALLPAPER_TOPBAR_OPACITY_MIN,
  WALLPAPER_VEIL_BLUR_MAX,
  WALLPAPER_VEIL_BLUR_MIN,
  WALLPAPER_VEIL_OPACITY_MAX,
  WALLPAPER_VEIL_OPACITY_MIN,
  createWallpaperId,
  createWallpaperRelPath,
  normalizeWallpaperView,
  wallpaperVeilAlpha,
  type WallpaperPreset,
  type WallpaperSettings as WallpaperSettingsModel,
  type WallpaperSurfaceTuning,
  type WallpaperView,
} from './model.ts'
import { WallpaperViewEditorDialog } from './WallpaperViewEditorDialog.tsx'

type WallpaperSettingsProps = {
  settings: WallpaperSettingsModel
  busy: boolean
  onPreviewSettings: (next: WallpaperSettingsModel) => void
  onCommitSettings: (next: WallpaperSettingsModel, toastMessage?: string) => Promise<void> | void
}

function WallpaperPreviewBox(props: {
  preset: WallpaperPreset | null
  src: string
  enabled: boolean
  veilPercent: number
  veilBlur: number
}): JSX.Element {
  const { preset, src, enabled, veilPercent, veilBlur } = props
  const blurFilter = veilBlur > 0 ? `blur(${veilBlur}px)` : 'none'
  return (
    <div className="cc-wallpaper-preview" data-wallpaper-preview="true">
      {preset && src ? (
        <>
          <img
            className="cc-wallpaper-preview__img"
            src={src}
            alt="当前壁纸预览"
            draggable={false}
            style={{
              objectPosition: `${preset.view.x}% ${preset.view.y}%`,
              transform: `scale(${preset.view.scale * 1.05})`,
              transformOrigin: `${preset.view.x}% ${preset.view.y}%`,
            }}
          />
          {enabled ? (
            <div
              className="cc-wallpaper-preview__veil"
              style={{
                backgroundColor: `color-mix(in srgb, var(--cc-canvas) ${veilPercent}%, transparent)`,
                backdropFilter: blurFilter,
                WebkitBackdropFilter: blurFilter,
              }}
            />
          ) : null}
          <div className="cc-wallpaper-preview__badge">
            {preset.name} · {preset.view.scale.toFixed(2)}×（{Math.round(preset.view.x)}% / {Math.round(preset.view.y)}%）
            {enabled ? '' : ' · 未启用'}
          </div>
        </>
      ) : (
        <div className="cc-wallpaper-empty">添加壁纸后在此预览</div>
      )}
    </div>
  )
}

function WallpaperSurfacePanel(props: {
  surface: WallpaperSurfaceTuning
  enabled: boolean
  busy: boolean
  onPreview: <K extends keyof WallpaperSurfaceTuning>(key: K, value: WallpaperSurfaceTuning[K]) => void
  onCommit: <K extends keyof WallpaperSurfaceTuning>(key: K, value: WallpaperSurfaceTuning[K]) => void
}): JSX.Element {
  const { surface, enabled, busy, onPreview, onCommit } = props
  return (
    <article className="cc-panel">
      <h2 className="cc-panel__title">表面融合调节</h2>
      <p className="cc-muted">
        {enabled
          ? '白纱底色自动取自当前主题画布色，透明度越低越透出壁纸，磨砂度越大背景越柔和。'
          : '启用壁纸后即可调节背景与顶栏的透明度和磨砂度。'}
      </p>

      <div className="cc-surface-tuning-grid">
        <RangeSlider
          label="背景白纱透明度"
          min={WALLPAPER_VEIL_OPACITY_MIN}
          max={WALLPAPER_VEIL_OPACITY_MAX}
          step={1}
          value={surface.veilOpacity}
          disabled={busy || !enabled}
          formatValue={v => `${v}%`}
          onChange={v => onPreview('veilOpacity', v)}
          onCommit={v => onCommit('veilOpacity', v)}
        />
        <RangeSlider
          label="背景磨砂度"
          min={WALLPAPER_VEIL_BLUR_MIN}
          max={WALLPAPER_VEIL_BLUR_MAX}
          step={1}
          value={surface.veilBlur}
          disabled={busy || !enabled}
          formatValue={v => `${v}px`}
          onChange={v => onPreview('veilBlur', v)}
          onCommit={v => onCommit('veilBlur', v)}
        />
        <RangeSlider
          label="顶栏透明度"
          min={WALLPAPER_TOPBAR_OPACITY_MIN}
          max={WALLPAPER_TOPBAR_OPACITY_MAX}
          step={1}
          value={surface.topbarOpacity}
          disabled={busy || !enabled}
          formatValue={v => `${v}%`}
          onChange={v => onPreview('topbarOpacity', v)}
          onCommit={v => onCommit('topbarOpacity', v)}
        />
        <RangeSlider
          label="顶栏磨砂度"
          min={WALLPAPER_TOPBAR_BLUR_MIN}
          max={WALLPAPER_TOPBAR_BLUR_MAX}
          step={1}
          value={surface.topbarBlur}
          disabled={busy || !enabled}
          formatValue={v => `${v}px`}
          onChange={v => onPreview('topbarBlur', v)}
          onCommit={v => onCommit('topbarBlur', v)}
        />
      </div>
    </article>
  )
}

export function WallpaperSettings(props: WallpaperSettingsProps): JSX.Element {
  const { settings, busy, onPreviewSettings, onCommitSettings } = props
  const call = useCall()
  const toast = useToast()
  const fileInputRef = React.useRef<HTMLInputElement | null>(null)
  const [editorOpen, setEditorOpen] = React.useState(false)
  const [uploading, setUploading] = React.useState(false)

  const activePreset =
    settings.presets.find(item => item.id === settings.activeId) ?? settings.presets[0] ?? null
  const activeSrc = useWallpaperSrc(activePreset)
  const veilPercent = Math.round(
    Math.max(1, wallpaperVeilAlpha(settings.surface.veilOpacity, settings.surface.veilBlur) * 100),
  )

  const toggleEnabled = () => {
    if (!activePreset && !settings.enabled) {
      toast.error(new Error('请先添加一张壁纸'), '无法启用壁纸')
      return
    }
    const nextEnabled = !settings.enabled
    void onCommitSettings(
      { ...settings, enabled: nextEnabled },
      nextEnabled ? `已启用壁纸：${activePreset?.name ?? ''}` : '已关闭壁纸',
    )
  }

  const selectPreset = (preset: WallpaperPreset) => {
    void onCommitSettings(
      { ...settings, enabled: true, activeId: preset.id },
      `已切换壁纸：${preset.name}`,
    )
  }

  const previewSurface = <K extends keyof WallpaperSurfaceTuning>(
    key: K,
    value: WallpaperSurfaceTuning[K],
  ) => {
    onPreviewSettings({
      ...settings,
      surface: { ...settings.surface, [key]: value },
    })
  }

  const commitSurface = <K extends keyof WallpaperSurfaceTuning>(
    key: K,
    value: WallpaperSurfaceTuning[K],
  ) => {
    void onCommitSettings({
      ...settings,
      surface: { ...settings.surface, [key]: value },
    })
  }

  const saveView = (nextView: WallpaperView) => {
    if (!activePreset) return
    const normalized = normalizeWallpaperView(nextView)
    const nextPresets = settings.presets.map(item =>
      item.id === activePreset.id ? { ...item, view: normalized } : item,
    )
    void onCommitSettings({ ...settings, presets: nextPresets }, '壁纸取景视角已保存')
  }

  const handleFileChange = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setUploading(true)
    try {
      const compressed = await compressWallpaperFile(file)
      if (!compressed) {
        toast.error(new Error('请选择 PNG / JPEG / WebP / GIF 等常见图片格式'), '图片处理失败')
        return
      }
      const id = createWallpaperId()
      const relPath = createWallpaperRelPath(id, compressed.ext)
      await call('wallpaper.write', {
        relPath,
        dataUrl: compressed.dataUrl,
      })
      setCachedWallpaperImage(relPath, compressed.dataUrl)
      const baseName = file.name.replace(/\.[^.]+$/, '').trim().slice(0, 32) || '自定义壁纸'
      const created: WallpaperPreset = {
        id,
        name: baseName,
        kind: 'file',
        relPath,
        view: { ...DEFAULT_WALLPAPER_VIEW },
      }
      await onCommitSettings(
        {
          ...settings,
          enabled: true,
          activeId: id,
          presets: [...settings.presets, created],
        },
        `壁纸「${baseName}」已添加`,
      )
    } catch (error) {
      toast.error(error, '添加壁纸失败')
    } finally {
      setUploading(false)
    }
  }

  const removePreset = async (preset: WallpaperPreset) => {
    if (preset.kind !== 'file' || !preset.relPath) return
    try {
      await call('wallpaper.delete', { relPath: preset.relPath })
      clearCachedWallpaperImage(preset.relPath)
      const remaining = settings.presets.filter(item => item.id !== preset.id)
      const nextActiveId =
        settings.activeId === preset.id ? (remaining[0]?.id ?? '') : settings.activeId
      await onCommitSettings(
        {
          ...settings,
          enabled: remaining.length > 0 ? settings.enabled : false,
          activeId: nextActiveId,
          presets: remaining,
        },
        `已删除壁纸「${preset.name}」`,
      )
    } catch (error) {
      toast.error(error, '删除壁纸失败')
    }
  }

  return (
    <div className="cc-settings-stack">
      <article className="cc-panel">
        <div className="cc-panel__head">
          <div>
            <h2 className="cc-panel__title">壁纸系统</h2>
            <p className="cc-muted">
              支持多套内置与本地上传壁纸预设，每张壁纸独立记忆拖拽取景位置与缩放倍率，并与当前主题色自动融合。
            </p>
          </div>
          <Switch
            checked={settings.enabled}
            disabled={busy || uploading || !activePreset}
            label="启用壁纸"
            onChange={toggleEnabled}
          />
        </div>

        <WallpaperPreviewBox
          preset={activePreset}
          src={activeSrc}
          enabled={settings.enabled}
          veilPercent={veilPercent}
          veilBlur={settings.surface.veilBlur}
        />

        <div className="cc-wallpaper-grid" role="listbox" aria-label="壁纸预设列表">
          {settings.presets.map(preset => (
            <WallpaperPresetCard
              key={preset.id}
              preset={preset}
              active={preset.id === activePreset?.id}
              disabled={busy || uploading}
              onSelect={() => selectPreset(preset)}
              onRemove={preset.kind === 'file' ? () => void removePreset(preset) : undefined}
            />
          ))}
        </div>

        <div className="cc-form__actions">
          <input
            ref={fileInputRef}
            type="file"
            accept="image/png,image/jpeg,image/webp,image/gif"
            hidden
            onChange={event => void handleFileChange(event)}
          />
          <Button
            variant="primary"
            disabled={busy || uploading}
            onClick={() => fileInputRef.current?.click()}
          >
            {uploading ? '处理中…' : '添加本地壁纸'}
          </Button>
          <Button
            variant="secondary"
            disabled={busy || uploading || !activePreset}
            onClick={() => setEditorOpen(true)}
          >
            调整取景
          </Button>
        </div>
      </article>

      <WallpaperSurfacePanel
        surface={settings.surface}
        enabled={settings.enabled}
        busy={busy}
        onPreview={previewSurface}
        onCommit={commitSurface}
      />

      {editorOpen && activePreset ? (
        <WallpaperViewEditorDialog
          key={activePreset.id}
          preset={activePreset}
          onSave={saveView}
          onClose={() => setEditorOpen(false)}
        />
      ) : null}
    </div>
  )
}

function WallpaperPresetCard(props: {
  preset: WallpaperPreset
  active: boolean
  disabled: boolean
  onSelect: () => void
  onRemove?: () => void
}): JSX.Element {
  const { preset, active, disabled, onSelect, onRemove } = props
  const src = useWallpaperSrc(preset)

  return (
    <div
      role="option"
      tabIndex={disabled ? -1 : 0}
      aria-selected={active}
      data-wallpaper-preset={preset.id}
      className={`cc-wallpaper-card${active ? ' is-active' : ''}`}
      onClick={disabled ? undefined : onSelect}
      onKeyDown={event => {
        if (disabled) return
        if (event.key !== 'Enter' && event.key !== ' ') return
        event.preventDefault()
        onSelect()
      }}
    >
      {src ? (
        <img
          className="cc-wallpaper-card__img"
          src={src}
          alt={preset.name}
          draggable={false}
          style={{ objectPosition: `${preset.view.x}% ${preset.view.y}%` }}
        />
      ) : (
        <div className="cc-wallpaper-empty">加载中</div>
      )}
      <span className="cc-wallpaper-card__label">{preset.name}</span>
      {onRemove ? (
        <button
          type="button"
          className="cc-wallpaper-card__delete"
          aria-label={`删除壁纸 ${preset.name}`}
          disabled={disabled}
          onClick={event => {
            event.stopPropagation()
            onRemove()
          }}
        >
          <IconClose size={11} />
        </button>
      ) : null}
    </div>
  )
}
