import * as React from 'react'
import { createPortal } from 'react-dom'
import { Button } from '../ui/Button.tsx'
import { IconClose, IconReset, IconZoomIn, IconZoomOut } from '../ui/Icons.tsx'
import { useWallpaperSrc } from './imageStore.ts'
import {
  DEFAULT_WALLPAPER_VIEW,
  WALLPAPER_MAX_SCALE,
  WALLPAPER_MIN_SCALE,
  applyWallpaperPanDrag,
  applyWallpaperWheelZoom,
  clampWallpaperScale,
  wallpaperViewsEqual,
  type WallpaperPreset,
  type WallpaperView,
} from './model.ts'

type DragState = {
  pointerId: number
  pointerX: number
  pointerY: number
  view: WallpaperView
}

type WallpaperViewEditorDialogProps = {
  preset: WallpaperPreset
  onSave: (view: WallpaperView) => void
  onClose: () => void
}

/** 壁纸取景弹窗：拖拽平移 + 滚轮/按钮缩放，三段式固定头尾；零 useEffect。 */
export function WallpaperViewEditorDialog(props: WallpaperViewEditorDialogProps): JSX.Element | null {
  const { preset, onSave, onClose } = props
  const src = useWallpaperSrc(preset)
  const [view, setView] = React.useState<WallpaperView>(() => ({ ...preset.view }))
  const [dragging, setDragging] = React.useState(false)
  const [aspect, setAspect] = React.useState(() =>
    typeof window === 'undefined' ? 16 / 9 : window.innerWidth / Math.max(1, window.innerHeight),
  )

  const previewRef = React.useRef<HTMLDivElement | null>(null)
  const cleanupRef = React.useRef<(() => void) | null>(null)
  const dragRef = React.useRef<DragState | null>(null)
  const focusedRef = React.useRef(false)

  const attachDialog = React.useCallback((node: HTMLDivElement | null) => {
    if (node && !focusedRef.current) {
      focusedRef.current = true
      node.focus({ preventScroll: true })
    }
  }, [])

  const attachPreview = React.useCallback((node: HTMLDivElement | null) => {
    cleanupRef.current?.()
    cleanupRef.current = null
    previewRef.current = node
    if (!node) return

    const onWheel = (event: WheelEvent) => {
      event.preventDefault()
      event.stopPropagation()
      setView(current => applyWallpaperWheelZoom(current, event.deltaY))
    }
    const onResize = () => {
      setAspect(window.innerWidth / Math.max(1, window.innerHeight))
    }
    node.addEventListener('wheel', onWheel, { passive: false })
    window.addEventListener('resize', onResize, { passive: true })
    cleanupRef.current = () => {
      node.removeEventListener('wheel', onWheel)
      window.removeEventListener('resize', onResize)
    }
  }, [])

  const beginDrag = (event: React.PointerEvent<HTMLDivElement>) => {
    const el = previewRef.current
    if (!el || event.button !== 0) return
    event.preventDefault()
    try {
      el.setPointerCapture(event.pointerId)
    } catch (error) {
      if (!(error instanceof DOMException)) throw error
    }
    dragRef.current = {
      pointerId: event.pointerId,
      pointerX: event.clientX,
      pointerY: event.clientY,
      view: { ...view },
    }
    setDragging(true)
  }

  const moveDrag = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current
    const el = previewRef.current
    if (!drag || !el || drag.pointerId !== event.pointerId) return
    setView(
      applyWallpaperPanDrag({
        startView: drag.view,
        deltaX: event.clientX - drag.pointerX,
        deltaY: event.clientY - drag.pointerY,
        viewportWidth: el.clientWidth,
        viewportHeight: el.clientHeight,
      }),
    )
  }

  const endDrag = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    dragRef.current = null
    setDragging(false)
    try {
      if (previewRef.current?.hasPointerCapture(event.pointerId)) {
        previewRef.current.releasePointerCapture(event.pointerId)
      }
    } catch (error) {
      if (!(error instanceof DOMException)) throw error
    }
  }

  const zoomBy = (factor: number) => {
    setView(current => ({
      ...current,
      scale: clampWallpaperScale(current.scale * factor, current.scale),
    }))
  }

  const isDefaultView = wallpaperViewsEqual(view, DEFAULT_WALLPAPER_VIEW)
  const atMinScale = view.scale <= WALLPAPER_MIN_SCALE + 0.001
  const atMaxScale = view.scale >= WALLPAPER_MAX_SCALE - 0.001

  if (typeof document === 'undefined') return null

  return createPortal(
    <div
      className="cc-modal-backdrop"
      role="presentation"
      onClick={onClose}
      onKeyDown={event => {
        if (event.key === 'Escape') onClose()
      }}
    >
      <div
        ref={attachDialog}
        tabIndex={-1}
        className="cc-modal cc-modal--wide"
        role="dialog"
        aria-modal="true"
        aria-label="调整壁纸取景"
        data-wallpaper-editor="true"
        onClick={event => event.stopPropagation()}
      >
        <div className="cc-modal__head">
          <h3>调整取景 · {preset.name}</h3>
          <button
            type="button"
            className="cc-icon-btn"
            aria-label="关闭取景弹窗"
            onClick={onClose}
          >
            <IconClose />
          </button>
        </div>

        <div className="cc-modal__body">
          <div className="cc-wallpaper-editor__stage-wrap">
            <div
              ref={attachPreview}
              className={`cc-wallpaper-editor__stage${dragging ? ' is-dragging' : ''}`}
              style={{ '--wp-aspect': String(aspect) } as React.CSSProperties}
              data-wallpaper-editor-stage="true"
              onPointerDown={beginDrag}
              onPointerMove={moveDrag}
              onPointerUp={endDrag}
              onPointerCancel={endDrag}
            >
              {src ? (
                <img
                  className="cc-wallpaper-editor__img"
                  src={src}
                  alt="壁纸取景预览"
                  draggable={false}
                  style={{
                    objectPosition: `${view.x}% ${view.y}%`,
                    transform: `scale(${view.scale})`,
                    transformOrigin: `${view.x}% ${view.y}%`,
                  }}
                />
              ) : (
                <div className="cc-wallpaper-empty">壁纸图片加载中…</div>
              )}
            </div>
          </div>

          <div className="cc-wallpaper-editor__toolbar">
            <div className="cc-wallpaper-editor__buttons">
              <Button variant="secondary" disabled={atMinScale} onClick={() => zoomBy(1 / 1.15)}>
                <IconZoomOut />
                <span>缩小</span>
              </Button>
              <Button variant="secondary" disabled={atMaxScale} onClick={() => zoomBy(1.15)}>
                <IconZoomIn />
                <span>放大</span>
              </Button>
              <Button
                variant="secondary"
                disabled={isDefaultView}
                onClick={() => setView({ ...DEFAULT_WALLPAPER_VIEW })}
              >
                <IconReset />
                <span>重置视角</span>
              </Button>
            </div>
            <span className="cc-muted cc-wallpaper-readout" data-wallpaper-readout="true">
              缩放 {view.scale.toFixed(2)}× · 位置 {Math.round(view.x)}% / {Math.round(view.y)}%
            </span>
          </div>

          <p className="cc-muted">
            拖拽预览区平移画面，滚轮或上方按钮调节缩放；点击「保存取景」后立即生效。
          </p>
        </div>

        <div className="cc-modal__actions">
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button
            variant="primary"
            onClick={() => {
              onSave(view)
              onClose()
            }}
          >
            保存取景
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  )
}
