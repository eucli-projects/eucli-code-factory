import assert from 'node:assert/strict'
import test from 'node:test'

import {
  IMAGE_MAX_SCALE,
  applyImagePan,
  applyImageWheelZoom,
  computeActualSizeView,
  computeFitView,
  normalizeWheelDelta,
  zoomImageAtPoint,
} from './imageZoomModel.ts'

void test('computeFitView: 大图等比缩放到视口内居中，小图保持 100% 不模糊放大', () => {
  const fitBig = computeFitView(800, 600, 2000, 1000, 40)
  assert.ok(fitBig.scale < 1, 'big image should scale down')
  assert.ok(Math.abs(fitBig.scale - 760 / 2000) < 1e-6)
  assert.ok(Math.abs(fitBig.tx - 20) < 1e-6)
  assert.ok(Math.abs(fitBig.ty - (600 - 1000 * fitBig.scale) / 2) < 1e-6)

  const fitSmall = computeFitView(800, 600, 200, 100, 40)
  assert.equal(fitSmall.scale, 1)
  assert.equal(fitSmall.tx, 300)
  assert.equal(fitSmall.ty, 250)
})

void test('computeActualSizeView: 保持 1:1 原始像素并居中', () => {
  const view = computeActualSizeView(800, 600, 1200, 900)
  assert.equal(view.scale, 1)
  assert.equal(view.tx, -200)
  assert.equal(view.ty, -150)
})

void test('zoomImageAtPoint & applyImageWheelZoom: 严格锁定鼠标指针下的图像坐标，连续丝滑缩放', () => {
  const initial = computeFitView(1000, 800, 1000, 800, 0)
  const anchorX = 735
  const anchorY = 240
  const imgXBefore = (anchorX - initial.tx) / initial.scale
  const imgYBefore = (anchorY - initial.ty) / initial.scale

  // 连续细粒度向上滚轮放大 5 步
  let view = initial
  for (let i = 0; i < 5; i += 1) {
    view = applyImageWheelZoom(view, {
      anchorX,
      anchorY,
      deltaY: -40,
      deltaMode: 0,
      fitScale: initial.scale,
    })
  }
  assert.ok(view.scale > initial.scale, 'wheel up should zoom in')
  const imgXAfter = (anchorX - view.tx) / view.scale
  const imgYAfter = (anchorY - view.ty) / view.scale
  assert.ok(Math.abs(imgXAfter - imgXBefore) < 1e-9, `anchor X drifted: ${imgXBefore} -> ${imgXAfter}`)
  assert.ok(Math.abs(imgYAfter - imgYBefore) < 1e-9, `anchor Y drifted: ${imgYBefore} -> ${imgYAfter}`)

  // 上限夹紧
  const clamped = zoomImageAtPoint(view, { anchorX, anchorY, factor: 1000, minScale: 0.05, maxScale: IMAGE_MAX_SCALE })
  assert.equal(clamped.scale, IMAGE_MAX_SCALE)
})

void test('normalizeWheelDelta & applyImagePan: 支持不同滚轮模式与 1:1 拖拽平移', () => {
  assert.equal(normalizeWheelDelta(100, 0), 100)
  assert.equal(normalizeWheelDelta(3, 1), 48)
  assert.equal(normalizeWheelDelta(1, 2), 240)
  assert.equal(normalizeWheelDelta(-9999, 0), -240)

  const panned = applyImagePan({ scale: 2, tx: 10, ty: 20 }, -35, 45)
  assert.deepEqual(panned, { scale: 2, tx: -25, ty: 65 })
})
