import type { FileContents } from '@pierre/diffs/react'
import type { GitContent, GitFileChange, GitFilePair } from '../../../api/types.ts'

/**
 * filePairOf 的结果：改动前后都存在、只有一侧存在（新增或删除），或者干脆不可显示。
 * 这样调用方按 kind 分支即可，无需再判断 null，类型上也不允许两侧同时缺失。
 */
export type FilePairFiles =
  | { kind: 'both'; oldFile: FileContents; newFile: FileContents }
  | { kind: 'added'; newFile: FileContents }
  | { kind: 'deleted'; oldFile: FileContents }
  | { kind: 'note'; note: string }

/**
 * filePairOf 把两侧内容转成 MultiFileDiff 的输入。
 *
 * 只有文本侧才交给 diff 计算：二进制与过大的文件说明原因，不做文本猜测；
 * 改名时两侧各用自己的路径，语言高亮才能按各自的扩展名判断。
 */
export function filePairOf(change: GitFileChange, pair: GitFilePair): FilePairFiles {
  const oldName = change.oldPath ?? change.path
  const before = sideFile(oldName, pair.before)
  const after = sideFile(change.path, pair.after)
  if (before === 'binary' || after === 'binary') return { kind: 'note', note: '二进制文件，不显示内容' }
  if (before === 'tooLarge' || after === 'tooLarge') return { kind: 'note', note: '文件过大，不显示内容' }
  if (before === null && after === null) return { kind: 'note', note: '这个文件没有可显示的内容' }
  if (before === null) return { kind: 'added', newFile: after as FileContents }
  if (after === null) return { kind: 'deleted', oldFile: before }
  return { kind: 'both', oldFile: before, newFile: after }
}

function sideFile(name: string, content: GitContent): FileContents | null | 'binary' | 'tooLarge' {
  switch (content.kind) {
    case 'absent':
      return null
    case 'text':
      return { name, contents: content.text ?? '' }
    case 'binary':
      return 'binary'
    default:
      return 'tooLarge'
  }
}

/** formatCommitTime 把 Unix 秒转成本地时间 MM-DD HH:mm；非法值返回「—」。 */
export function formatCommitTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '—'
  const d = new Date(seconds * 1000)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
