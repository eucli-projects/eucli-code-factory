import assert from 'node:assert/strict'
import test from 'node:test'

import { classifyMediaFile, formatMediaDuration } from './mediaModel.ts'

void test('classifyMediaFile: 精确识别常见图片、SVG 与视频扩展名，普通代码返回 null', () => {
  assert.deepEqual(classifyMediaFile('assets/banner.PNG'), { kind: 'image', ext: 'png', isSvg: false })
  assert.deepEqual(classifyMediaFile('photos/a.jpeg'), { kind: 'image', ext: 'jpeg', isSvg: false })
  assert.deepEqual(classifyMediaFile('icons/logo.svg'), { kind: 'image', ext: 'svg', isSvg: true })
  assert.deepEqual(classifyMediaFile('assets/hero.webp'), { kind: 'image', ext: 'webp', isSvg: false })
  assert.deepEqual(classifyMediaFile('assets/photo.avif'), { kind: 'image', ext: 'avif', isSvg: false })
  assert.deepEqual(classifyMediaFile('clips/demo.mp4'), { kind: 'video', ext: 'mp4', isSvg: false })
  assert.deepEqual(classifyMediaFile('clips/demo.WEBM'), { kind: 'video', ext: 'webm', isSvg: false })
  assert.deepEqual(classifyMediaFile('clips/screen.mov'), { kind: 'video', ext: 'mov', isSvg: false })
  assert.deepEqual(classifyMediaFile('clips/movie.mkv'), { kind: 'video', ext: 'mkv', isSvg: false })
  assert.equal(classifyMediaFile('src/app.tsx'), null)
  assert.equal(classifyMediaFile('Makefile'), null)
  assert.equal(classifyMediaFile('.env'), null)
})

void test('formatMediaDuration: 格式化秒数为 MM:SS 或 H:MM:SS，非法值返回空串', () => {
  assert.equal(formatMediaDuration(0), '00:00')
  assert.equal(formatMediaDuration(5.4), '00:05')
  assert.equal(formatMediaDuration(125), '02:05')
  assert.equal(formatMediaDuration(3661), '1:01:01')
  assert.equal(formatMediaDuration(Number.NaN), '')
  assert.equal(formatMediaDuration(-3), '')
})
