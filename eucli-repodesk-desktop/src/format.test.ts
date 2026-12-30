import assert from 'node:assert/strict'
import test from 'node:test'
import { formatTime, shortCommit, spaceKindLabel, spaceName, spaceRootLabel } from './format.ts'

void test('formatTime 把合法时间格式化成本地 MM-DD HH:mm:ss', () => {
  const iso = new Date(2026, 10, 19, 9, 5, 7).toISOString()
  assert.equal(formatTime(iso), '11-19 09:05:07')
})

void test('formatTime 对缺失与非法输入返回破折号', () => {
  assert.equal(formatTime(undefined), '—')
  assert.equal(formatTime(''), '—')
  assert.equal(formatTime('not-a-time'), '—')
})

void test('shortCommit 取前 7 位', () => {
  assert.equal(shortCommit('0123456789abcdef'), '0123456')
  assert.equal(shortCommit('abc'), 'abc')
  assert.equal(shortCommit(undefined), '—')
  assert.equal(shortCommit(''), '—')
})

void test('spaceName 取路径最后一段，兼容两种分隔符与末尾分隔符', () => {
  assert.equal(spaceName('E:\\a\\b-dev-space'), 'b-dev-space')
  assert.equal(spaceName('/x/y/'), 'y')
  assert.equal(spaceName('C:\\z\\'), 'z')
  assert.equal(spaceName(''), '')
})

void test('spaceKindLabel 与 spaceRootLabel 覆盖全部形态与缺省值', () => {
  assert.equal(spaceKindLabel('multi-repo'), '多仓库目录')
  assert.equal(spaceKindLabel('multi-repo', 3), '3 个仓库')
  assert.equal(spaceKindLabel('repo'), 'Git 仓库')
  assert.equal(spaceKindLabel('folder'), '文件夹')
  assert.equal(spaceKindLabel(undefined), '未探测')
  assert.equal(spaceRootLabel('multi-repo'), '目录根目录')
  assert.equal(spaceRootLabel('repo'), '仓库根目录')
  assert.equal(spaceRootLabel('folder'), '文件夹根目录')
  assert.equal(spaceRootLabel(undefined), '仓库根目录')
})
