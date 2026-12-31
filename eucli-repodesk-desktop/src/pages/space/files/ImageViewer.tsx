import * as React from 'react'
import { Button } from '../../../ui/Button.tsx'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { IconReset, IconZoomIn, IconZoomOut } from '../../../ui/Icons.tsx'
import {
  IMAGE_MAX_SCALE,
  accumulateZoomGlide,
  applyImagePan,
  computeActualSizeView,
  computeFitView,
  resolveMinZoomScale,
  stepZoomGlide,
  wheelZoomFactor,
  type ImageViewport,
  type ZoomGlideState,
} from './imageZoomModel.ts'

export type ImageViewerProps = {
  src: string
  alt: string
  filePath: string
  isSvg?: boolean
  onDimensions?: (dims: { width: number; height: number } | undefined) => void
  onRetry?: () => void
}

type NaturalSize = { width: number; height: number }
type DragAnchor = { pointerId: number; x: number; y: number; view: ImageViewport }

const STAGE_PADDING = 36
const BUTTON_ZOOM_FACTOR = 1.25

function resolveFitView(stage: HTMLDivElement | null, natural: NaturalSize | null): ImageViewport {
  if (!stage || !natural) return { scale: 1, tx: 0, ty: 0 }
  return computeFitView(stage.clientWidth, stage.clientHeight, natural.width, natural.height, STAGE_PADDING)
}

/**
 * ImageViewer 提供原生图片直显、以鼠标指针为不动点的连续丝滑滚轮缩放、
 * 1:1 拖拽平移、双击切换与透明棋盘底；严格零 useEffect、零定时器。
 */
export function ImageViewer(props: ImageViewerProps): JSX.Element {
  const { src, alt, filePath, isSvg = false, onDimensions, onRetry } = props
  const [natural, setNatural] = React.useState<NaturalSize | null>(null)
  const [view, setView] = React.useState<ImageViewport>({ scale: 1, tx: 0, ty: 0 })
  const [mode, setMode] = React.useState<'fit' | 'free'>('fit')
  const [dragging, setDragging] = React.useState(false)
  const [checker, setChecker] = React.useState(isSvg)
  const [loadError, setLoadError] = React.useState(false)

  const stageRef = React.useRef<HTMLDivElement | null>(null)
  const naturalRef = React.useRef<NaturalSize | null>(null)
  const modeRef = React.useRef<'fit' | 'free'>('fit')
  const viewRef = React.useRef<ImageViewport>(view)
  const dragRef = React.useRef<DragAnchor | null>(null)
  const glideRef = React.useRef<ZoomGlideState | null>(null)
  const rafRef = React.useRef<number | null>(null)
  const lastFrameRef = React.useRef<number>(0)
  const cleanupRef = React.useRef<(() => void) | null>(null)

  viewRef.current = view
  modeRef.current = mode
  naturalRef.current = natural

  const cancelGlide = React.useCallback(() => {
    if (rafRef.current !== null && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(rafRef.current)
    }
    rafRef.current = null
    glideRef.current = null
    lastFrameRef.current = 0
  }, [])

  const startGlideAt = React.useCallback(
    (anchorX: number, anchorY: number, factor: number, fitScale: number) => {
      if (!Number.isFinite(factor) || factor <= 0 || factor === 1) return
      const minScale = resolveMinZoomScale(fitScale)
      glideRef.current = accumulateZoomGlide(viewRef.current, glideRef.current, {
        anchorX,
        anchorY,
        factor,
        minScale,
        maxScale: IMAGE_MAX_SCALE,
      })
      setMode('free')
      if (typeof requestAnimationFrame !== 'function') {
        const g = glideRef.current
        const snapped = {
          scale: g.targetScale,
          tx: g.anchorX - g.imgX * g.targetScale,
          ty: g.anchorY - g.imgY * g.targetScale,
        }
        viewRef.current = snapped
        setView(snapped)
        glideRef.current = null
        return
      }
      if (rafRef.current !== null) return
      lastFrameRef.current = performance.now()
      const tick = (now: number) => {
        const glide = glideRef.current
        if (!glide) {
          rafRef.current = null
          return
        }
        const dt = now - lastFrameRef.current
        lastFrameRef.current = now
        const { view: nextView, done } = stepZoomGlide(viewRef.current, glide, dt)
        viewRef.current = nextView
        setView(nextView)
        if (done) {
          glideRef.current = null
          rafRef.current = null
          return
        }
        rafRef.current = requestAnimationFrame(tick)
      }
      rafRef.current = requestAnimationFrame(tick)
    },
    [],
  )

  const attachStage = React.useCallback(
    (node: HTMLDivElement | null) => {
      cleanupRef.current?.()
      cleanupRef.current = null
      cancelGlide()
      stageRef.current = node
      if (!node) return

      const onWheel = (event: WheelEvent) => {
        const nat = naturalRef.current
        if (!nat) return
        event.preventDefault()
        event.stopPropagation()
        const factor = wheelZoomFactor(event.deltaY, event.deltaMode)
        if (factor === 1) return
        const rect = node.getBoundingClientRect()
        const fit = computeFitView(rect.width, rect.height, nat.width, nat.height, STAGE_PADDING)
        startGlideAt(event.clientX - rect.left, event.clientY - rect.top, factor, fit.scale)
      }

      node.addEventListener('wheel', onWheel, { passive: false })

      let observer: ResizeObserver | null = null
      if (typeof ResizeObserver !== 'undefined') {
        observer = new ResizeObserver(() => {
          if (modeRef.current === 'fit' && naturalRef.current) {
            setView(resolveFitView(node, naturalRef.current))
          }
        })
        observer.observe(node)
      }

      cleanupRef.current = () => {
        cancelGlide()
        node.removeEventListener('wheel', onWheel)
        observer?.disconnect()
      }
    },
    [cancelGlide, startGlideAt],
  )

  const handleLoad = (event: React.SyntheticEvent<HTMLImageElement>) => {
    cancelGlide()
    const img = event.currentTarget
    const width = Math.max(1, img.naturalWidth || img.width || 300)
    const height = Math.max(1, img.naturalHeight || img.height || 300)
    const dims = { width, height }
    naturalRef.current = dims
    setNatural(dims)
    setLoadError(false)
    setMode('fit')
    setView(resolveFitView(stageRef.current, dims))
    onDimensions?.(dims)
  }

  const handleError = () => {
    cancelGlide()
    setLoadError(true)
    onDimensions?.(undefined)
  }

  const handlePointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
    const el = stageRef.current
    if (!el || !natural || event.button !== 0) return
    event.preventDefault()
    cancelGlide()
    try {
      el.setPointerCapture(event.pointerId)
    } catch (error) {
      if (!(error instanceof DOMException)) throw error
    }
    dragRef.current = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, view: viewRef.current }
    setMode('free')
    setDragging(true)
  }

  const handlePointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    setView(applyImagePan(drag.view, event.clientX - drag.x, event.clientY - drag.y))
  }

  const handlePointerEnd = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    dragRef.current = null
    setDragging(false)
    try {
      if (stageRef.current?.hasPointerCapture(event.pointerId)) {
        stageRef.current.releasePointerCapture(event.pointerId)
      }
    } catch (error) {
      if (!(error instanceof DOMException)) throw error
    }
  }

  const zoomAtCenter = (factor: number) => {
    const el = stageRef.current
    if (!el || !natural) return
    const fit = resolveFitView(el, natural)
    startGlideAt(el.clientWidth / 2, el.clientHeight / 2, factor, fit.scale)
  }

  const resetFit = () => {
    if (!natural) return
    cancelGlide()
    setMode('fit')
    setView(resolveFitView(stageRef.current, natural))
  }

  const setActualSize = () => {
    const el = stageRef.current
    if (!el || !natural) return
    cancelGlide()
    setMode('free')
    setView(computeActualSizeView(el.clientWidth, el.clientHeight, natural.width, natural.height))
  }

  const handleDoubleClick = (event: React.MouseEvent<HTMLDivElement>) => {
    const el = stageRef.current
    if (!el || !natural) return
    if (mode === 'free') {
      resetFit()
      return
    }
    const rect = el.getBoundingClientRect()
    const targetScale = viewRef.current.scale < 0.95 ? 1 : 2
    const fit = resolveFitView(el, natural)
    startGlideAt(event.clientX - rect.left, event.clientY - rect.top, targetScale / viewRef.current.scale, fit.scale)
  }

  if (loadError) {
    return (
      <div className="cc-media-fallback">
        <EmptyState
          title="图片加载失败"
          detail={`无法解码或读取 ${filePath}，若连接的是旧版外部服务端请先升级并重启。`}
          action={onRetry ? <Button onClick={onRetry}>重试</Button> : undefined}
        />
      </div>
    )
  }

  const zoomPercent = Math.round(view.scale * 100)

  return (
    <div
      className="cc-media-viewer"
      data-media-viewer="image"
      data-zoom-percent={String(zoomPercent)}
      data-zoom-scale={view.scale.toFixed(4)}
      data-zoom-tx={view.tx.toFixed(2)}
      data-zoom-ty={view.ty.toFixed(2)}
    >
      <div
        ref={attachStage}
        className={`cc-media-stage cc-media-stage--image${checker ? ' cc-media-stage--checker' : ''}${dragging ? ' is-dragging' : ''}`}
        role="region"
        aria-label={`图片预览 ${alt}`}
        data-image-stage="true"
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerEnd}
        onPointerCancel={handlePointerEnd}
        onDoubleClick={handleDoubleClick}
      >
        {!natural ? <div className="cc-media-loading">正在加载图片…</div> : null}
        <img
          className={`cc-media-image${natural ? ' is-ready' : ''}`}
          src={src}
          alt={alt}
          draggable={false}
          onLoad={handleLoad}
          onError={handleError}
          style={
            natural
              ? {
                  width: `${natural.width}px`,
                  height: `${natural.height}px`,
                  transform: `translate3d(${view.tx}px, ${view.ty}px, 0) scale(${view.scale})`,
                }
              : undefined
          }
        />
      </div>

      <div className="cc-media-toolbar" role="toolbar" aria-label="图片缩放控制">
        <button
          type="button"
          className="cc-media-toolbar__btn"
          aria-label="缩小"
          title="缩小"
          onClick={() => zoomAtCenter(1 / BUTTON_ZOOM_FACTOR)}
        >
          <IconZoomOut size={14} />
        </button>
        <span className="cc-media-toolbar__readout" data-image-zoom-readout="true">
          {zoomPercent}%
        </span>
        <button
          type="button"
          className="cc-media-toolbar__btn"
          aria-label="放大"
          title="放大"
          onClick={() => zoomAtCenter(BUTTON_ZOOM_FACTOR)}
        >
          <IconZoomIn size={14} />
        </button>
        <button
          type="button"
          className={`cc-media-toolbar__pill${mode === 'fit' ? ' is-active' : ''}`}
          title="适应窗口"
          onClick={resetFit}
        >
          <IconReset size={13} />
          <span>适应</span>
        </button>
        <button
          type="button"
          className={`cc-media-toolbar__pill${Math.abs(view.scale - 1) < 0.01 ? ' is-active' : ''}`}
          title="按 1:1 原始像素查看"
          onClick={setActualSize}
        >
          1:1
        </button>
        <button
          type="button"
          className={`cc-media-toolbar__pill${checker ? ' is-active' : ''}`}
          aria-pressed={checker}
          title="切换透明棋盘背景"
          onClick={() => setChecker(v => !v)}
        >
          棋盘底
        </button>
      </div>
    </div>
  )
}
