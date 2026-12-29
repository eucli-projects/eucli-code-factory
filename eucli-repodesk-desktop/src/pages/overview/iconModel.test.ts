import assert from 'node:assert/strict'
import test from 'node:test'
import { MAX_ICON_SVG_BYTES, defaultMonogram, inspectSvgPreview, svgToDataUri } from './iconModel.ts'

void test('inspectSvgPreview 支持合法 SVG 并自动补齐 xmlns 命名空间', () => {
  const result = inspectSvgPreview('<svg viewBox="0 0 32 32"><circle cx="16" cy="16" r="12" fill="#1f5f4f"/></svg>')
  assert.equal(result.kind, 'valid')
  assert.ok(result.svg.includes('xmlns="http://www.w3.org/2000/svg"'))
  assert.ok(result.dataUri.startsWith('data:image/svg+xml;charset=utf-8,'))
  assert.ok(decodeURIComponent(result.dataUri).includes('<circle'))
})

void test('inspectSvgPreview 允许 XML 声明、注释、自闭合根标签与页内 # 引用', () => {
  const withProlog =
    '<?xml version="1.0" encoding="UTF-8"?><!-- demo --><svg viewBox="0 0 24 24"><defs><linearGradient id="g"/></defs><rect fill="url(#g)" width="24" height="24"/><use href="#g"/></svg>'
  assert.equal(inspectSvgPreview(withProlog).kind, 'valid')
  assert.equal(inspectSvgPreview('<svg viewBox="0 0 16 16" />').kind, 'valid')
})

void test('inspectSvgPreview 空输入返回 empty 且 svgToDataUri 返回 undefined', () => {
  assert.deepEqual(inspectSvgPreview(''), { kind: 'empty' })
  assert.deepEqual(inspectSvgPreview('   \n\t '), { kind: 'empty' })
  assert.equal(svgToDataUri(undefined), undefined)
})

void test('inspectSvgPreview 拒绝脚本、事件属性、外链、DOCTYPE 与超大体积', () => {
  const badCases = [
    '<div>not svg</div>',
    '<!DOCTYPE svg><svg viewBox="0 0 10 10"></svg>',
    '<svg viewBox="0 0 10 10"><script>alert(1)</script></svg>',
    '<svg viewBox="0 0 10 10"><foreignObject><body/></foreignObject></svg>',
    '<svg viewBox="0 0 10 10" onload="alert(1)"></svg>',
    '<svg viewBox="0 0 10 10"><image href="https://evil.example/a.png"/></svg>',
    '<svg viewBox="0 0 10 10"><style>@import url(https://evil.example/a.css);</style></svg>',
    '<svg viewBox="0 0 10 10"><rect style="fill:url(https://evil.example/a.svg#g)"/></svg>',
    `<svg viewBox="0 0 10 10">${'a'.repeat(MAX_ICON_SVG_BYTES)}</svg>`,
  ]
  for (const sample of badCases) {
    const res = inspectSvgPreview(sample)
    assert.equal(res.kind, 'invalid', `预期拒绝样本：${sample.slice(0, 60)}`)
    assert.equal(svgToDataUri(sample), undefined)
  }
})

void test('defaultMonogram 提取稳定且克制的占位字母印记', () => {
  assert.equal(defaultMonogram('E:\\proj\\agent-deck-dev-space'), 'AD')
  assert.equal(defaultMonogram('E:\\proj\\repodesk-dev-space'), 'RE')
  assert.equal(defaultMonogram('E:\\proj\\Factorio'), 'FA')
  assert.equal(defaultMonogram('E:\\proj\\示例仓库'), '示')
  assert.equal(defaultMonogram(''), 'R')
})
