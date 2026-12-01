import assert from 'node:assert/strict'
import test from 'node:test'
import {
  feedbackKindLabel,
  feedbackStatusLabel,
  formatTime,
  prStatusLabel,
  prStatusTone,
  shortCommit,
  spaceName,
} from './format.ts'

test('formatTime 把合法时间格式化成本地 MM-DD HH:mm:ss', () => {
  const iso = new Date(2026, 10, 19, 9, 5, 7).toISOString()
  assert.equal(formatTime(iso), '11-19 09:05:07')
})

test('formatTime 对缺失与非法输入返回破折号', () => {
  assert.equal(formatTime(undefined), '—')
  assert.equal(formatTime(''), '—')
  assert.equal(formatTime('not-a-time'), '—')
})

test('shortCommit 取前 7 位', () => {
  assert.equal(shortCommit('0123456789abcdef'), '0123456')
  assert.equal(shortCommit('abc'), 'abc')
  assert.equal(shortCommit(undefined), '—')
  assert.equal(shortCommit(''), '—')
})

test('spaceName 取路径最后一段，兼容两种分隔符与末尾分隔符', () => {
  assert.equal(spaceName('E:\\a\\b-dev-space'), 'b-dev-space')
  assert.equal(spaceName('/x/y/'), 'y')
  assert.equal(spaceName('C:\\z\\'), 'z')
  assert.equal(spaceName(''), '')
})

test('反馈标签覆盖全部取值', () => {
  assert.equal(feedbackKindLabel('pain'), '卡手')
  assert.equal(feedbackKindLabel('bug'), '缺陷')
  assert.equal(feedbackKindLabel('idea'), '想法')
  assert.equal(feedbackKindLabel('doc'), '文档')

  assert.equal(feedbackStatusLabel('open'), '待处理')
  assert.equal(feedbackStatusLabel('resolved'), '已解决')
  assert.equal(feedbackStatusLabel('dismissed'), '已驳回')
})

test('PR 状态文案与色调覆盖全部取值', () => {
  assert.equal(prStatusLabel('open'), '待处理')
  assert.equal(prStatusLabel('merged'), '已合并')
  assert.equal(prStatusLabel('closed'), '已关闭')

  assert.equal(prStatusTone('open'), 'warn')
  assert.equal(prStatusTone('merged'), 'ok')
  assert.equal(prStatusTone('closed'), 'neutral')
})
