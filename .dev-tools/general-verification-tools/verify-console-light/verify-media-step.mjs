import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import zlib from 'node:zlib'

function crc32(buf) {
  let c = 0xffffffff
  for (let i = 0; i < buf.length; i += 1) {
    c ^= buf[i]
    for (let k = 0; k < 8; k += 1) {
      c = (c >>> 1) ^ (0xedb88320 & -(c & 1))
    }
  }
  return (c ^ 0xffffffff) >>> 0
}

function pngChunk(type, data) {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length, 0)
  const tag = Buffer.from(type, 'ascii')
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(Buffer.concat([tag, data])), 0)
  return Buffer.concat([len, tag, data, crc])
}

/** 纯 Node 构造合法的 64×64 RGBA PNG，供真实浏览器渲染与滚轮锚点缩放验收。 */
function createSamplePng(width = 64, height = 64) {
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(width, 0)
  ihdr.writeUInt32BE(height, 4)
  ihdr[8] = 8
  ihdr[9] = 6
  const stride = width * 4 + 1
  const raw = Buffer.alloc(stride * height)
  for (let y = 0; y < height; y += 1) {
    const row = y * stride
    raw[row] = 0
    for (let x = 0; x < width; x += 1) {
      const px = row + 1 + x * 4
      raw[px] = (x * 4) & 0xff
      raw[px + 1] = (y * 4) & 0xff
      raw[px + 2] = 180
      raw[px + 3] = 255
    }
  }
  const idat = zlib.deflateSync(raw)
  return Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    pngChunk('IHDR', ihdr),
    pngChunk('IDAT', idat),
    pngChunk('IEND', Buffer.alloc(0)),
  ])
}

const SAMPLE_SVG = [
  '<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96" viewBox="0 0 96 96">',
  '  <rect x="8" y="8" width="80" height="80" rx="16" fill="#2d7a64"/>',
  '  <circle cx="48" cy="48" r="22" fill="#f7f4ec"/>',
  '</svg>',
  '',
].join('\n')

/** 643 字节合法 32×32 1 秒 VP8 WebM 视频样本（纯常量，无需外置转码器），用于真实解码、倍速与 HTTP 206 流式校验。 */
const SAMPLE_WEBM = Buffer.from(
  [
    'GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJC',
    'hYECGFOAZwEAAAAAAAJTEU2bdLpNu4tTq4QVSalmU6yB',
    'oU27i1OrhBZUrmtTrIHWTbuMU6uEElTDZ1OsggEjTbuM',
    'U6uEHFO7a1OsggI97AEAAAAAAABZAAAAAAAAAAAAAAAA',
    'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
    'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
    'AAAAAAAAAAAAAAAVSalmsCrXsYMPQkBNgIxMYXZmNjEu',
    'Ny4xMDBXQYxMYXZmNjEuNy4xMDBEiYhAj0AAAAAAABZU',
    'rmvIrgEAAAAAAAA/14EBc8WIHN6DypoWHc+cgQAitZyD',
    'dW5kiIEAhoVWX1ZQOIOBASPjg4QL68IA4JCwgSC6gSCa',
    'gQJVsIRVuYEBElTDZ/tzc59jwIBnyJlFo4dFTkNPREVS',
    'SIeMTGF2ZjYxLjcuMTAwc3PWY8CLY8WIHN6DypoWHc9n',
    'yKFFo4dFTkNPREVSRIeUTGF2YzYxLjE5LjEwMSBsaWJ2',
    'cHhnyKFFo4hEVVJBVElPTkSHkzAwOjAwOjAxLjAwMDAw',
    'MDAwMAAfQ7Z1QJTngQCjs4EAAIBwAgCdASogACAAAEcI',
    'hYWIhYSIAgICdPLGZmLYAP75kcjA/998P/774f/33w/y',
    'UKOVgQDIALEBAAEQEAAYABhYL/QACHAAo5WBAZAAsQEA',
    'ARAQABgAGFgv9AAIcACjlYECWACxAQABEBAAGAAYWC/0',
    'AAhwAKOVgQMgALEBAAEQEAAYABhYL/QACHAAHFO7a5G7',
    'j7OBALeK94EB8YIBo/CBAw==',
  ].join(''),
  'base64',
)

/**
 * 校验图片与视频原生预览闭环：
 * 1. PNG 图片直接加载渲染、以鼠标指针为锚点平滑连续滚轮缩放（图像锚点像素零漂移）、无关文件变动不重置缩放与棋盘底切换；
 * 2. SVG 默认以图片预览渲染，点击「源码」切换至语法高亮编辑器；
 * 3. WebM 视频渲染原生播放器完成真实解码与倍速切换，对应 /media 流接口真实支持 HTTP 206 Partial Content Range 请求。
 */
export async function verifyMediaPreviewStep({ page, state, reporter }) {
  fs.writeFileSync(path.join(state.folderRoot, 'sample-preview.png'), createSamplePng(64, 64))
  fs.writeFileSync(path.join(state.folderRoot, 'sample-vector.svg'), SAMPLE_SVG, 'utf8')
  fs.writeFileSync(path.join(state.folderRoot, 'sample-clip.webm'), SAMPLE_WEBM)

  await page.clickByText('.cc-card__header', state.folderName)
  await page.waitForFunction('Boolean(document.querySelector(".cc-files-tab"))', {
    timeoutMs: 30_000,
    label: '进入目录准备验证图片与视频预览',
  })
  // 显式切到树状根目录浏览，不受前序偏好校验残留的层级下钻位置影响。
  await page.clickByText('.cc-files-pane-head .cc-segmented__item', '树状')
  await page.waitForFunction('Boolean(document.querySelector(".cc-files-tree"))', {
    timeoutMs: 15_000,
    label: '切回树状浏览模式定位根目录媒体文件',
  })
  await page.clickByText('.cc-files-bar__status-row button', '刷新')
  await page.waitForFunction(
    '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "sample-preview.png")',
    { timeoutMs: 20_000, label: '目录列表刷出 sample-preview.png' },
  )

  // 1. PNG 原生加载与指针锚定滚轮缩放
  await page.clickByText('.cc-files-tree__row, .cc-drilldown-row', 'sample-preview.png')
  await page.waitForFunction(
    `(() => {
      const img = document.querySelector('[data-media-viewer="image"] img.cc-media-image');
      return Boolean(img && img.classList.contains('is-ready') && img.complete && img.naturalWidth === 64 && img.naturalHeight === 64);
    })()`,
    { timeoutMs: 20_000, label: 'PNG 图片经本机 /media 流真实加载完成（64×64）' },
  )

  const zoomProbe = await page.evaluate(`(() => {
    const viewer = document.querySelector('[data-media-viewer="image"]');
    const stage = document.querySelector('[data-image-stage="true"]');
    const rect = stage.getBoundingClientRect();
    const anchorX = Math.round(rect.width * 0.68);
    const anchorY = Math.round(rect.height * 0.34);
    const readState = () => ({
      scale: Number(viewer.getAttribute('data-zoom-scale')),
      tx: Number(viewer.getAttribute('data-zoom-tx')),
      ty: Number(viewer.getAttribute('data-zoom-ty')),
    });
    const before = readState();
    const imgXBefore = (anchorX - before.tx) / before.scale;
    const imgYBefore = (anchorY - before.ty) / before.scale;
    for (let i = 0; i < 4; i += 1) {
      stage.dispatchEvent(new WheelEvent('wheel', {
        deltaY: -60,
        deltaMode: 0,
        clientX: rect.left + anchorX,
        clientY: rect.top + anchorY,
        bubbles: true,
        cancelable: true,
      }));
    }
    return { before, anchorX, anchorY, imgXBefore, imgYBefore };
  })()`)

  await page.waitForFunction(
    `Number(document.querySelector('[data-media-viewer="image"]')?.getAttribute('data-zoom-scale') || 0) > ${(zoomProbe.before.scale * 1.4).toFixed(4)}`,
    { timeoutMs: 10_000, label: '连续滚轮向上触发图片平滑放大' },
  )
  const afterZoom = await page.evaluate(`(() => {
    const viewer = document.querySelector('[data-media-viewer="image"]');
    const scale = Number(viewer.getAttribute('data-zoom-scale'));
    const tx = Number(viewer.getAttribute('data-zoom-tx'));
    const ty = Number(viewer.getAttribute('data-zoom-ty'));
    const imgXAfter = (${zoomProbe.anchorX} - tx) / scale;
    const imgYAfter = (${zoomProbe.anchorY} - ty) / scale;
    return { scale, tx, ty, imgXAfter, imgYAfter };
  })()`)
  assert.ok(afterZoom.scale > zoomProbe.before.scale * 1.3, '滚轮连续放大应显著提高缩放倍率')
  assert.ok(
    Math.abs(afterZoom.imgXAfter - zoomProbe.imgXBefore) < 0.05 &&
      Math.abs(afterZoom.imgYAfter - zoomProbe.imgYBefore) < 0.05,
    `鼠标指针所指图像坐标应保持锚定不动：before=(${zoomProbe.imgXBefore}, ${zoomProbe.imgYBefore}) after=(${afterZoom.imgXAfter}, ${afterZoom.imgYAfter})`,
  )

  await page.clickByText('.cc-media-toolbar button', '棋盘底')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-media-stage--checker"))',
    { timeoutMs: 5_000, label: '切换透明棋盘底生效' },
  )

  // 回归锁：同目录其他无关文件变动触发自动刷新时，不得重置当前图片的缩放倍率。
  fs.writeFileSync(path.join(state.folderRoot, 'unrelated-ping.txt'), 'ping\n', 'utf8')
  await page.waitForFunction(
    '[...document.querySelectorAll(".cc-files-tree__name")].some(node => node.textContent === "unrelated-ping.txt")',
    { timeoutMs: 15_000, label: '无关文件新增触发目录自动刷新' },
  )
  const scaleAfterUnrelated = await page.evaluate(
    `Number(document.querySelector('[data-media-viewer="image"]')?.getAttribute('data-zoom-scale') || 0)`,
  )
  assert.ok(
    scaleAfterUnrelated > zoomProbe.before.scale * 1.3,
    `无关文件变动不得重置图片缩放视角：got ${scaleAfterUnrelated}`,
  )

  // 2. SVG 默认图片预览，并支持一键切到源码编辑器
  await page.clickByText('.cc-files-tree__row, .cc-drilldown-row', 'sample-vector.svg')
  await page.waitForFunction(
    `(() => {
      const img = document.querySelector('[data-media-viewer="image"] img.cc-media-image');
      return Boolean(img && img.complete && img.naturalWidth > 0);
    })()`,
    { timeoutMs: 15_000, label: 'SVG 默认以图片模式渲染' },
  )
  await page.clickByText('.cc-files-preview__actions .cc-segmented__item', '源码')
  await page.waitForFunction(
    'Boolean(document.querySelector(".cc-files-editor"))',
    { timeoutMs: 10_000, label: 'SVG 点击源码切换至代码编辑器' },
  )

  // 3. WebM 视频原生播放器真实解码、倍速控制 + /media 真实 HTTP 206 Partial Content 流式校验
  await page.clickByText('.cc-files-tree__row, .cc-drilldown-row', 'sample-clip.webm')
  await page.waitForFunction(
    `(() => {
      const v = document.querySelector('[data-media-viewer="video"] video[data-video-player="true"]');
      return Boolean(v && v.readyState >= 1 && v.videoWidth === 32 && v.videoHeight === 32 && v.duration > 0.5);
    })()`,
    { timeoutMs: 20_000, label: 'WebM 视频在原生播放器中真实解码就绪（32×32）' },
  )
  await page.clickByText('.cc-media-toolbar button', '1.5×')
  const videoDom = await page.evaluate(`(() => {
    const video = document.querySelector('video[data-video-player="true"]');
    return {
      hasControls: Boolean(video?.controls),
      playbackRate: video?.playbackRate || 0,
      videoWidth: video?.videoWidth || 0,
      videoHeight: video?.videoHeight || 0,
      src: video?.getAttribute('src') || '',
    };
  })()`)
  assert.ok(videoDom.src.includes('/media?'), `视频 src 应指向本机流式代理，实际：${videoDom.src}`)
  const resp = await fetch(videoDom.src, { headers: { Range: 'bytes=0-3' } })
  const bytes = new Uint8Array(await resp.arrayBuffer())
  const videoProbe = {
    hasControls: videoDom.hasControls,
    playbackRate: videoDom.playbackRate,
    videoWidth: videoDom.videoWidth,
    videoHeight: videoDom.videoHeight,
    status: resp.status,
    contentType: resp.headers.get('content-type') || '',
    acceptRanges: resp.headers.get('accept-ranges') || '',
    magicHex: [...bytes].map(b => b.toString(16).padStart(2, '0')).join(' '),
  }
  assert.deepEqual(videoProbe, {
    hasControls: true,
    playbackRate: 1.5,
    videoWidth: 32,
    videoHeight: 32,
    status: 206,
    contentType: 'video/webm',
    acceptRanges: 'bytes',
    magicHex: '1a 45 df a3',
  })

  await page.clickByText('.cc-space-sidebar button', '总览')
  await page.waitForFunction(`document.querySelectorAll('.cc-card').length === 4`, {
    timeoutMs: 30_000,
    label: '媒体预览校验完成返回总览',
  })

  reporter.fact('mediaPreview', { zoomBefore: zoomProbe.before.scale, zoomAfter: afterZoom.scale, videoStatus: videoProbe.status })
}
