import materialIconSvgs from 'virtual:material-icon-svgs'
import { svgToDataUri } from './fileIconModel.ts'

const dataUriCache = new Map<string, string>()

/** 按需懒编码并缓存官方 Material Icon Theme 的 SVG Data URI，每个图标整个会话只编码一次。 */
export function getFileIconDataUri(svgStem: string): string | undefined {
  const cached = dataUriCache.get(svgStem)
  if (cached !== undefined) return cached
  const svg = Object.prototype.hasOwnProperty.call(materialIconSvgs, svgStem)
    ? materialIconSvgs[svgStem]
    : undefined
  if (!svg) return undefined
  const uri = svgToDataUri(svg)
  dataUriCache.set(svgStem, uri)
  return uri
}
