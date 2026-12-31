export type ImageViewport = {
  scale: number
  tx: number
  ty: number
}

export type ZoomGlideState = {
  targetScale: number
  anchorX: number
  anchorY: number
  imgX: number
  imgY: number
}

export const IMAGE_MIN_SCALE = 0.05
export const IMAGE_MAX_SCALE = 32
const WHEEL_LINE_PX = 16
const WHEEL_PAGE_PX = 400
const WHEEL_DELTA_CLAMP = 240
const WHEEL_ZOOM_SENSITIVITY = 0.0018
const SMOOTH_ZOOM_TAU_MS = 42
const SMOOTH_ZOOM_EPSILON = 0.0012

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

/** 计算适配当前视口的初始缩放与居中偏移：大图完整放入留白框内，小图维持 100% 原始清晰度。 */
export function computeFitView(
  stageWidth: number,
  stageHeight: number,
  imageWidth: number,
  imageHeight: number,
  padding = 32,
): ImageViewport {
  if (stageWidth <= 0 || stageHeight <= 0 || imageWidth <= 0 || imageHeight <= 0) {
    return { scale: 1, tx: 0, ty: 0 }
  }
  const availW = Math.max(1, stageWidth - padding)
  const availH = Math.max(1, stageHeight - padding)
  const scale = Math.min(1, availW / imageWidth, availH / imageHeight)
  return {
    scale,
    tx: (stageWidth - imageWidth * scale) / 2,
    ty: (stageHeight - imageHeight * scale) / 2,
  }
}

/** 计算 1:1 原始像素居中视角。 */
export function computeActualSizeView(
  stageWidth: number,
  stageHeight: number,
  imageWidth: number,
  imageHeight: number,
): ImageViewport {
  if (stageWidth <= 0 || stageHeight <= 0 || imageWidth <= 0 || imageHeight <= 0) {
    return { scale: 1, tx: 0, ty: 0 }
  }
  return {
    scale: 1,
    tx: (stageWidth - imageWidth) / 2,
    ty: (stageHeight - imageHeight) / 2,
  }
}

/** 将不同滚轮模式（像素/行/页）统一归一化为有界像素步进，兼容普通鼠标滚轮与高精度触控板。 */
export function normalizeWheelDelta(deltaY: number, deltaMode: number): number {
  if (!Number.isFinite(deltaY) || deltaY === 0) return 0
  const scaled =
    deltaMode === 1
      ? deltaY * WHEEL_LINE_PX
      : deltaMode === 2
        ? deltaY * WHEEL_PAGE_PX
        : deltaY
  return clamp(scaled, -WHEEL_DELTA_CLAMP, WHEEL_DELTA_CLAMP)
}

/** 以指定舞台坐标 (anchorX, anchorY) 为绝对不动点缩放图像，保持鼠标指针所指像素零漂移。 */
export function zoomImageAtPoint(
  view: ImageViewport,
  options: {
    anchorX: number
    anchorY: number
    factor: number
    minScale: number
    maxScale: number
  },
): ImageViewport {
  const { anchorX, anchorY, factor, minScale, maxScale } = options
  if (!Number.isFinite(factor) || factor <= 0 || view.scale <= 0) return view
  const nextScale = clamp(view.scale * factor, minScale, maxScale)
  const ratio = nextScale / view.scale
  return {
    scale: nextScale,
    tx: anchorX - (anchorX - view.tx) * ratio,
    ty: anchorY - (anchorY - view.ty) * ratio,
  }
}

/** 由滚轮增量计算连续指数缩放倍率因子；零增量返回 1。 */
export function wheelZoomFactor(deltaY: number, deltaMode: number): number {
  const normDelta = normalizeWheelDelta(deltaY, deltaMode)
  if (normDelta === 0) return 1
  return Math.exp(-normDelta * WHEEL_ZOOM_SENSITIVITY)
}

/** 计算给定适配缩放下允许的最小缩放下界。 */
export function resolveMinZoomScale(fitScale: number): number {
  return Math.min(IMAGE_MIN_SCALE, Math.max(0.01, fitScale * 0.25))
}

/** 以连续指数曲线响应鼠标滚轮缩放，保持鼠标指针位置下的图像像素精准不动。 */
export function applyImageWheelZoom(
  view: ImageViewport,
  options: {
    anchorX: number
    anchorY: number
    deltaY: number
    deltaMode: number
    fitScale: number
  },
): ImageViewport {
  const factor = wheelZoomFactor(options.deltaY, options.deltaMode)
  if (factor === 1) return view
  return zoomImageAtPoint(view, {
    anchorX: options.anchorX,
    anchorY: options.anchorY,
    factor,
    minScale: resolveMinZoomScale(options.fitScale),
    maxScale: IMAGE_MAX_SCALE,
  })
}

/** 创建或续接以指针为不动点的平滑缩放目标，连滚自动叠加目标倍率。 */
export function accumulateZoomGlide(
  current: ImageViewport,
  prevGlide: ZoomGlideState | null,
  options: {
    anchorX: number
    anchorY: number
    factor: number
    minScale: number
    maxScale: number
  },
): ZoomGlideState {
  const { anchorX, anchorY, factor, minScale, maxScale } = options
  const baseScale = prevGlide ? prevGlide.targetScale : current.scale
  const safeBase = baseScale > 0 ? baseScale : 1
  const safeCur = current.scale > 0 ? current.scale : 1
  const targetScale = clamp(safeBase * factor, minScale, maxScale)
  return {
    targetScale,
    anchorX,
    anchorY,
    imgX: (anchorX - current.tx) / safeCur,
    imgY: (anchorY - current.ty) / safeCur,
  }
}

/** 推进一帧对数尺度指数阻尼缩放，保证任意中间帧与终帧鼠标指针所指图像坐标精确不动。 */
export function stepZoomGlide(
  current: ImageViewport,
  glide: ZoomGlideState,
  dtMs: number,
): { view: ImageViewport; done: boolean } {
  if (current.scale <= 0 || glide.targetScale <= 0) {
    return { view: current, done: true }
  }
  const logDiff = Math.log(glide.targetScale / current.scale)
  if (Math.abs(logDiff) <= SMOOTH_ZOOM_EPSILON) {
    return {
      view: {
        scale: glide.targetScale,
        tx: glide.anchorX - glide.imgX * glide.targetScale,
        ty: glide.anchorY - glide.imgY * glide.targetScale,
      },
      done: true,
    }
  }
  const clampedDt = clamp(Number.isFinite(dtMs) ? dtMs : 16, 1, 64)
  const alpha = 1 - Math.exp(-clampedDt / SMOOTH_ZOOM_TAU_MS)
  const nextScale = Math.exp(Math.log(current.scale) + logDiff * alpha)
  return {
    view: {
      scale: nextScale,
      tx: glide.anchorX - glide.imgX * nextScale,
      ty: glide.anchorY - glide.imgY * nextScale,
    },
    done: false,
  }
}

/** 1:1 拖拽平移画布。 */
export function applyImagePan(startView: ImageViewport, deltaX: number, deltaY: number): ImageViewport {
  return {
    scale: startView.scale,
    tx: startView.tx + deltaX,
    ty: startView.ty + deltaY,
  }
}
