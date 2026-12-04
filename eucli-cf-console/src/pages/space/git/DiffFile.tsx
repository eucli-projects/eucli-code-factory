import * as React from 'react'
import { CodeView } from '@pierre/diffs/react'
import type { FileDiffMetadata } from '@pierre/diffs/react'
import { parseDiffFromFile } from '@pierre/diffs'
import type { GitFileChange } from '../../../api/types.ts'
import { FileRow } from './FileDiffView.tsx'
import type { FileEntry } from './FileDiffView.tsx'
import { filePairOf } from './filePair.ts'

/**
 * diff 渲染选项：左右对照、跟随系统主题、未改动的行可折叠展开。
 *
 * 文件表头关掉：右侧一次只显示一个被选中的文件，
 * 左侧那一行已经写明路径、改动种类与增删行数，这里再写一遍纯属重复。
 */
const DIFF_OPTIONS = {
  theme: { dark: 'pierre-dark', light: 'pierre-light' },
  themeType: 'system',
  diffStyle: 'split',
  hunkSeparators: 'line-info',
  overflow: 'scroll',
  disableFileHeader: true,
} as const

/** 可用 diff 渲染的一个文件：两份内容已转成库要的元数据。 */
type ReadyItem = {
  id: string
  fileDiff: FileDiffMetadata
  change: GitFileChange
}

/**
 * FileDiffList 把一组文件放进一个虚拟化列表里渲染。
 *
 * 关键在「虚拟化」：无论一次改动是一百个文件还是一千个，实际被渲染的只有看得到的那几屏。
 * 早先每个文件各用一个独立组件直接渲染，全部展开时一千个 diff 同时解析与高亮，
 * 全部渲染完之后依然卡——现在是按需渲染，规模不影响手感。
 */
export function FileDiffList(props: {
  changes: GitFileChange[]
  contents: Map<string, FileEntry>
  loading: boolean
}): JSX.Element {
  const { changes, contents, loading } = props

  // 把已取到内容的文件转成库要的元数据。解析本身不便宜，按内容缓存。
  const items = React.useMemo<ReadyItem[]>(() => {
    const ready: ReadyItem[] = []
    for (const change of changes) {
      const entry = contents.get(change.path)
      if (!entry || entry.error || !entry.before || !entry.after) continue
      const files = filePairOf(change, { before: entry.before, after: entry.after })
      if (files.kind === 'note') continue
      const oldFile = files.kind === 'deleted' || files.kind === 'both' ? files.oldFile : null
      const newFile = files.kind === 'added' || files.kind === 'both' ? files.newFile : null
      if (!oldFile && !newFile) continue
      ready.push({ id: change.path, fileDiff: parseDiffFromFile(oldFile, newFile, { context: 4 }), change })
    }
    return ready
  }, [changes, contents])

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
          items={items.map(item => ({ id: item.id, type: 'diff' as const, fileDiff: item.fileDiff }))}
          options={DIFF_OPTIONS}
          className="cc-git-codeview"
          // 不再画文件表头：右侧一次只显示一个被选中的文件，
          // 左侧那一行已经写明路径、种类与增删行数，这里再写一遍是重复。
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
