import * as React from 'react'
import { MultiFileDiff } from '@pierre/diffs/react'
import type { GitFileChange } from '../../../api/types.ts'
import { DiffPlaceholder, FileRow, useFilePair } from './FileDiffView.tsx'
import type { DiffSide } from './FileDiffView.tsx'
import { filePairOf } from './filePair.ts'
import type { FilePairFiles } from './filePair.ts'

/** diff 渲染选项：左右对照、跟随系统主题、未改动的行可折叠展开。放在模块作用域，保持引用稳定。 */
const DIFF_OPTIONS = {
  theme: { dark: 'pierre-dark', light: 'pierre-light' },
  themeType: 'system',
  diffStyle: 'split',
  hunkSeparators: 'line-info',
  overflow: 'scroll',
  disableFileHeader: true,
} as const

export type DiffFileProps = {
  space: string
  kind: DiffSide
  target: string
  commit: string
  change: GitFileChange
}

/**
 * DiffFile 渲染一个文件的改动：服务器给改动前后两份内容，这里交给 MultiFileDiff 计算并显示。
 *
 * 标题行显示路径、种类与增删行数，未展开时也要看得到；diff 本体关掉自带表头，避免重复。
 * 改动较小的文件默认展开，较大的先收起，点一下标题行再展开，避免一次渲染几十个大文件。
 */
export function DiffFile(props: DiffFileProps): JSX.Element {
  const { space, kind, target, commit, change } = props
  const pair = useFilePair(space, kind, target, commit, change)

  if (pair.error) return <DiffPlaceholder change={change} note={pair.error.message} />
  if (pair.loading || !pair.data) return <DiffPlaceholder change={change} note="读取文件内容…" />
  const files = filePairOf(change, pair.data)
  if (files.kind === 'note') return <DiffPlaceholder change={change} note={files.note} />
  return (
    <details className="cc-git-diff" open={isSmall(change)}>
      <summary className="cc-git-diff__summary">
        <FileRow change={change} />
      </summary>
      <DiffBody files={files} />
    </details>
  )
}

/** isSmall 判断改动是否小到可以直接展开：没有统计（二进制等）时展开，只是显示一行说明。 */
function isSmall(change: GitFileChange): boolean {
  if (!change.stats) return true
  return change.stats.added + change.stats.removed <= 400
}

/** DiffBody 按两侧是否存在分别交给 MultiFileDiff：新增与删除要显式传 null。 */
function DiffBody(props: { files: FilePairFiles }): JSX.Element | null {
  const { files } = props
  switch (files.kind) {
    case 'both':
      return <MultiFileDiff oldFile={files.oldFile} newFile={files.newFile} options={DIFF_OPTIONS} />
    case 'added':
      return <MultiFileDiff oldFile={null} newFile={files.newFile} options={DIFF_OPTIONS} />
    case 'deleted':
      return <MultiFileDiff oldFile={files.oldFile} newFile={null} options={DIFF_OPTIONS} />
    default:
      return null
  }
}

