import { useThemeMode } from '../../../theme/ThemeStyle.tsx'
import { IconFile, IconFolder } from '../../../ui/Icons.tsx'
import { getFileIconDataUri } from './fileIconAssets.ts'
import { resolveFileEntryIcon, type FileIconEntryKind } from './fileIconModel.ts'

export type FileEntryIconProps = {
  name: string
  kind?: FileIconEntryKind
  expanded?: boolean
  size?: number
  className?: string
}

/**
 * FileEntryIcon 根据文件名、条目形态（文件/目录/链接/子模块）、目录展开态与当前明暗主题，
 * 渲染 VS Code Material Icon Theme 对应的彩色矢量图标。
 */
export function FileEntryIcon(props: FileEntryIconProps): JSX.Element {
  const { name, kind = 'file', expanded = false, size = 16, className } = props
  const themeMode = useThemeMode()
  const resolved = resolveFileEntryIcon({ name, kind, expanded, themeMode })
  const src = getFileIconDataUri(resolved.svgStem)
  const classes = className ? `cc-file-icon ${className}` : 'cc-file-icon'

  if (!src) {
    return kind === 'dir' || kind === 'submodule' ? (
      <IconFolder size={size} className={classes} />
    ) : (
      <IconFile size={size} className={classes} />
    )
  }

  return (
    <img
      src={src}
      alt=""
      aria-hidden="true"
      draggable={false}
      width={size}
      height={size}
      className={classes}
      data-file-icon={resolved.iconId}
    />
  )
}
