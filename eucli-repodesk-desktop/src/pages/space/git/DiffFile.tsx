import * as React from 'react'
import { CodeView } from '@pierre/diffs/react'
import type { GitFileChange } from '../../../api/types.ts'
import { useThemeMode } from '../../../theme/index.ts'
import { buildCodeViewDiffItems } from './diffItems.ts'
import { FileRow } from './FileDiffView.tsx'
import type { FileEntry } from './FileDiffView.tsx'

const BASE_DIFF_OPTIONS = {
  theme: { dark: 'pierre-dark', light: 'pierre-light' },
  diffStyle: 'split',
  hunkSeparators: 'line-info',
  overflow: 'scroll',
  disableFileHeader: true,
} as const

/**
 * FileDiffList 把一组文件放进一个虚拟化列表里渲染。
 *
 * 关键在「虚拟化」：无论一次改动是一百个文件还是一千个，实际被渲染的只有看得到的那几屏。
 * 每个条目附带内容版本指纹，确保同名未提交文件在磁盘继续改动时能原地触发重绘；主题模式跟随当前颜色预设。
 */
export function FileDiffList(props: {
  changes: GitFileChange[]
  contents: Map<string, FileEntry>
  loading: boolean
}): JSX.Element {
  const { changes, contents, loading } = props
  const themeMode = useThemeMode()
  const options = React.useMemo(
    () => ({ ...BASE_DIFF_OPTIONS, themeType: themeMode }),
    [themeMode],
  )

  // 把已取到内容的文件转成 CodeView 需要的带版本条目；解析本身不便宜，按输入缓存。
  const items = React.useMemo(() => buildCodeViewDiffItems(changes, contents), [changes, contents])

  // 没法显示 diff 的文件（二进制、过大、读取失败）单独列出说明，不占列表里的渲染。
  const notes = changes.filter(change => {
    const entry = contents.get(change.path)
    if (!entry) return false
    return Boolean(entry.error) || !entry.before || !entry.after
  })

  if (loading && items.length === 0) {
    return <p className="cc-git-diff__note">读取文件内容…</p>
  }

  return (
    <div className="cc-git-filelist-body">
      {items.length > 0 ? (
        <CodeView
          items={items}
          options={options}
          className="cc-git-codeview"
        />
      ) : null}
      {notes.map(change => {
        const entry = contents.get(change.path)
        const note = entry?.error ?? (entry ? '这个文件没有可显示的内容' : '读取文件内容…')
        return (
          <div className="cc-git-diff" key={change.path}>
            <FileRow change={change} />
            <p className="cc-git-diff__note">{note}</p>
          </div>
        )
      })}
    </div>
  )
}
