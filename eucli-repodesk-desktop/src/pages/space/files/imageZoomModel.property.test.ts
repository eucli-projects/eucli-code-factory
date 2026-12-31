import assert from 'node:assert/strict'
import test from 'node:test'
import fc from 'fast-check'

import {
  IMAGE_MAX_SCALE,
  accumulateZoomGlide,
  applyImageWheelZoom,
  computeFitView,
  resolveMinZoomScale,
  stepZoomGlide,
  wheelZoomFactor,
} from './imageZoomModel.ts'

void test('属性：任意视口、指针锚点与滚轮步进下，鼠标指针所指图像坐标保持精确不动且缩放单调有界', () => {
  fc.assert(
    fc.property(
      fc.integer({ min: 100, max: 2400 }),
      fc.integer({ min: 100, max: 1600 }),
      fc.integer({ min: 1, max: 6000 }),
      fc.integer({ min: 1, max: 6000 }),
      fc.double({ min: 0, max: 2400, noNaN: true }),
      fc.double({ min: 0, max: 1600, noNaN: true }),
      fc.array(fc.double({ min: -300, max: 300, noNaN: true }), { minLength: 1, maxLength: 12 }),
      (stageW, stageH, imgW, imgH, anchorX, anchorY, deltas) => {
        const fit = computeFitView(stageW, stageH, imgW, imgH, 24)
        assert.ok(fit.scale > 0 && fit.scale <= 1)
        assert.ok(imgW * fit.scale <= stageW + 1e-6)
        assert.ok(imgH * fit.scale <= stageH + 1e-6)

        let view = fit
        const imgX0 = (anchorX - view.tx) / view.scale
        const imgY0 = (anchorY - view.ty) / view.scale

        for (const deltaY of deltas) {
          const prevScale = view.scale
          view = applyImageWheelZoom(view, {
            anchorX,
            anchorY,
            deltaY,
            deltaMode: 0,
            fitScale: fit.scale,
          })
          if (deltaY < 0) assert.ok(view.scale >= prevScale - 1e-12)
          if (deltaY > 0) assert.ok(view.scale <= prevScale + 1e-12)
          assert.ok(Number.isFinite(view.scale) && Number.isFinite(view.tx) && Number.isFinite(view.ty))
          const imgX1 = (anchorX - view.tx) / view.scale
          const imgY1 = (anchorY - view.ty) / view.scale
          assert.ok(Math.abs(imgX1 - imgX0) < 1e-5, `anchor X drifted: ${imgX0} -> ${imgX1}`)
          assert.ok(Math.abs(imgY1 - imgY0) < 1e-5, `anchor Y drifted: ${imgY0} -> ${imgY1}`)
        }
      },
    ),
    { numRuns: 150 },
  )
})

void test('属性：对数尺度平滑阻尼的任意中间帧与终帧均保持指针图像坐标零漂移且单调收敛', () => {
  fc.assert(
    fc.property(
      fc.integer({ min: 160, max: 2000 }),
      fc.integer({ min: 160, max: 1400 }),
      fc.integer({ min: 16, max: 4000 }),
      fc.integer({ min: 16, max: 4000 }),
      fc.double({ min: 0, max: 1600, noNaN: true, noDefaultInfinity: true }),
      fc.double({ min: 0, max: 1200, noNaN: true, noDefaultInfinity: true }),
      fc.double({ min: -240, max: 240, noNaN: true, noDefaultInfinity: true }),
      (stageW, stageH, imgW, imgH, anchorX, anchorY, deltaY) => {
        const fit = computeFitView(stageW, stageH, imgW, imgH, 24)
        const factor = wheelZoomFactor(deltaY, 0)
        const imgX0 = (anchorX - fit.tx) / fit.scale
        const imgY0 = (anchorY - fit.ty) / fit.scale
        const glide = accumulateZoomGlide(fit, null, {
          anchorX,
          anchorY,
          factor,
          minScale: resolveMinZoomScale(fit.scale),
          maxScale: IMAGE_MAX_SCALE,
        })

        let cur = fit
        let done = false
        for (let frame = 0; frame < 40 && !done; frame += 1) {
          const prevScale = cur.scale
          const step = stepZoomGlide(cur, glide, 16)
          cur = step.view
          done = step.done
          const imgX = (anchorX - cur.tx) / cur.scale
          const imgY = (anchorY - cur.ty) / cur.scale
          assert.ok(Math.abs(imgX - imgX0) < 1e-5, `glide X drifted: ${imgX0} -> ${imgX}`)
          assert.ok(Math.abs(imgY - imgY0) < 1e-5, `glide Y drifted: ${imgY0} -> ${imgY}`)
          if (glide.targetScale >= prevScale) assert.ok(cur.scale >= prevScale - 1e-9)
          else assert.ok(cur.scale <= prevScale + 1e-9)
        }
        assert.equal(done, true)
        assert.ok(Math.abs(cur.scale - glide.targetScale) < 1e-5)
      },
    ),
    { numRuns: 120 },
  )
})
