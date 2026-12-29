import { defaultMonogram, svgToDataUri } from './iconModel.ts'

export type SpaceIconSize = 'card' | 'row' | 'compact'

export type SpaceIconProps = {
  iconSvg?: string
  root: string
  size: SpaceIconSize
}

/** SpaceIcon 在卡片、列表行与详情头部渲染仓库自定义 SVG（经 <img> Data URI 沙箱隔离），未配置时渲染统一的默认占位印记。 */
export function SpaceIcon(props: SpaceIconProps): JSX.Element {
  const { iconSvg, root, size } = props
  const dataUri = svgToDataUri(iconSvg)

  if (dataUri) {
    return (
      <span className={`cc-space-icon cc-space-icon--${size} cc-space-icon--custom`} aria-hidden="true">
        <img className="cc-space-icon__img" src={dataUri} alt="" draggable={false} />
      </span>
    )
  }

  return (
    <span className={`cc-space-icon cc-space-icon--${size} cc-space-icon--default`} aria-hidden="true">
      <span className="cc-space-icon__monogram">{defaultMonogram(root)}</span>
    </span>
  )
}
