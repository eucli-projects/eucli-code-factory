import { spaceName } from '../../format.ts'

/** 与服务端保持一致的 SVG 最大体积（64 KiB）。 */
export const MAX_ICON_SVG_BYTES = 64 * 1024

export type SvgPreviewResult =
  | { kind: 'empty' }
  | { kind: 'valid'; svg: string; dataUri: string }
  | { kind: 'invalid'; reason: string }

const SVG_NS = 'http://www.w3.org/2000/svg'
const FORBIDDEN_TAG_RE =
  /<\s*(?:[a-z0-9_-]+:)?(?:script|foreignobject|iframe|object|embed|applet|audio|video|base|meta|link)(?=[\s/>])/i
const EVENT_ATTR_RE = /<[^>]+\son[a-z0-9_-]+\s*=/i
const REF_ATTR_RE = /\b(?:[a-z0-9_-]+:)?(?:href|src)\s*=\s*(?:"([^"]*)"|'([^']*)')/gi
const CSS_URL_RE = /url\(\s*['"]?\s*([^)'"]+)/gi
const DANGEROUS_CSS_RE = /(?:javascript:|vbscript:|expression\s*\(|@import)/i

/** 剥离首尾空白、XML 声明与首尾注释，便于快速判断根标签是否为 <svg>。 */
function stripOuterProlog(raw: string): string {
  let text = raw.trim()
  while (true) {
    if (text.startsWith('<?xml')) {
      const end = text.indexOf('?>')
      if (end < 0) return text
      text = text.slice(end + 2).trimStart()
      continue
    }
    if (text.startsWith('<!--')) {
      const end = text.indexOf('-->')
      if (end < 0) return text
      text = text.slice(end + 3).trimStart()
      continue
    }
    break
  }
  while (text.endsWith('-->')) {
    const start = text.lastIndexOf('<!--')
    if (start < 0) break
    text = text.slice(0, start).trimEnd()
  }
  return text
}

/** 校验预览用 SVG 不含脚本、事件处理器或外部资源引用（保存时由服务端做最终权威 XML 校验）。 */
function findDangerousPattern(svg: string): string | undefined {
  if (/<!(?:doctype|entity)\b/i.test(svg)) return '不允许包含 DOCTYPE 或实体声明'
  if (FORBIDDEN_TAG_RE.test(svg)) return '包含不允许的脚本或外部嵌入标签'
  if (EVENT_ATTR_RE.test(svg)) return '不允许包含 on* 事件属性'
  if (DANGEROUS_CSS_RE.test(svg)) return '包含不安全的脚本协议或样式语句'

  for (const match of svg.matchAll(REF_ATTR_RE)) {
    const value = (match[1] ?? match[2] ?? '').trim()
    if (value !== '' && !value.startsWith('#')) return '仅允许页内 # 引用，禁止外部链接'
  }
  for (const match of svg.matchAll(CSS_URL_RE)) {
    const value = (match[1] ?? '').trim()
    if (value !== '' && !value.startsWith('#')) return '样式中的 url() 仅允许引用页内 # 片段'
  }
  return undefined
}

/** <img> 渲染 SVG Data URI 时必须具备 SVG 命名空间；若缺失则自动补齐在根节点上。 */
function ensureSvgNamespace(svg: string): string {
  const openEnd = svg.indexOf('>')
  if (openEnd < 0) return svg
  const openTag = svg.slice(0, openEnd + 1)
  if (/\bxmlns\s*=/i.test(openTag)) return svg
  const injected = openTag.replace(/^<svg\b/i, `$& xmlns="${SVG_NS}"`)
  return injected + svg.slice(openEnd + 1)
}

/** 检查一段 SVG 源码是否可安全预览，并生成供 <img> 沙箱渲染的 Data URI。 */
export function inspectSvgPreview(raw: string | undefined): SvgPreviewResult {
  const trimmed = (raw ?? '').trim()
  if (!trimmed) return { kind: 'empty' }
  if (new TextEncoder().encode(trimmed).length > MAX_ICON_SVG_BYTES) {
    return { kind: 'invalid', reason: 'SVG 内容不能超过 64 KiB' }
  }
  const body = stripOuterProlog(trimmed)
  const validRoot =
    /^<svg(?:\s[^>]*)?>[\s\S]*<\/svg>$/i.test(body) || /^<svg(?:\s[^>]*)?\/>$/i.test(body)
  if (!validRoot) return { kind: 'invalid', reason: '请输入以 <svg> 开头并以 </svg> 结尾的完整 SVG 代码' }

  const danger = findDangerousPattern(body)
  if (danger) return { kind: 'invalid', reason: danger }

  const normalized = ensureSvgNamespace(body)
  return {
    kind: 'valid',
    svg: normalized,
    dataUri: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(normalized)}`,
  }
}

/** 将已保存的 SVG 字符串转为可直接交给 <img src> 的安全 Data URI；无效或空时返回 undefined。 */
export function svgToDataUri(raw: string | undefined): string | undefined {
  const result = inspectSvgPreview(raw)
  return result.kind === 'valid' ? result.dataUri : undefined
}

const CJK_CHAR_RE = /[\u3400-\u9fff\uf900-\ufaff]/

/** 为尚未设置自定义 SVG 的仓库生成克制、统一的 1~2 位占位字母印记。 */
export function defaultMonogram(root: string): string {
  const core = spaceName(root).replace(/[-_.]dev[-_.]space$/i, '').trim()
  const tokens = core.split(/[-_.\s]+/).filter(Boolean)
  if (tokens.length === 0) return 'R'

  const firstChars = Array.from(tokens[0])
  if (CJK_CHAR_RE.test(firstChars[0])) return firstChars[0]
  if (tokens.length === 1) {
    return firstChars.slice(0, 2).join('').toUpperCase()
  }
  const secondChars = Array.from(tokens[1])
  return `${firstChars[0]}${secondChars[0]}`.toUpperCase()
}
