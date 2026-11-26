import assert from 'node:assert/strict'
import test from 'node:test'
import {
  feedbackKindLabel,
  feedbackStatusLabel,
  formatDuration,
  formatTime,
  jobKindLabel,
  jobStateLabel,
  jobStateTone,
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

test('formatDuration 覆盖四个区间的边界', () => {
  assert.equal(formatDuration(999), '999毫秒')
  assert.equal(formatDuration(1000), '1.0秒')
  assert.equal(formatDuration(59_999), '60.0秒')
  assert.equal(formatDuration(60_000), '1分00秒')
  assert.equal(formatDuration(3_599_999), '59分59秒')
  assert.equal(formatDuration(3_600_000), '1时00分')
  assert.equal(formatDuration(7_320_000), '2时02分')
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

test('jobKindLabel 覆盖全部作业类型', () => {
  assert.deepEqual(
    {
      init: jobKindLabel('init'),
      open: jobKindLabel('open'),
      'data-seed': jobKindLabel('data-seed'),
      'instance-start': jobKindLabel('instance-start'),
      'instance-stop': jobKindLabel('instance-stop'),
      verify: jobKindLabel('verify'),
      retire: jobKindLabel('retire'),
      round: jobKindLabel('round'),
    },
    {
      init: '创建开发空间',
      open: '开分支',
      'data-seed': '生成基线数据',
      'instance-start': '启动调试实例',
      'instance-stop': '停止调试实例',
      verify: '自测',
      retire: '退役分支',
      round: '合并一轮',
    },
  )
})

test('jobStateLabel 与 jobStateTone 覆盖全部作业状态', () => {
  assert.equal(jobStateLabel('queued'), '排队中')
  assert.equal(jobStateLabel('running'), '运行中')
  assert.equal(jobStateLabel('succeeded'), '成功')
  assert.equal(jobStateLabel('failed'), '失败')

  assert.equal(jobStateTone('queued'), 'neutral')
  assert.equal(jobStateTone('running'), 'run')
  assert.equal(jobStateTone('succeeded'), 'ok')
  assert.equal(jobStateTone('failed'), 'bad')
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
