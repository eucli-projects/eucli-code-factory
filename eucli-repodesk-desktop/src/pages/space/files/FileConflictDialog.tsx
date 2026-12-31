import * as React from 'react'
import { parseDiffFromFile } from '@pierre/diffs'
import { CodeView } from '@pierre/diffs/react'
import type { FileSaveConflict } from '../../../api/types.ts'
import { useThemeMode } from '../../../theme/index.ts'
import { formatBytes } from './fileTreeModel.ts'
import { normalizeToLf } from './fileEditorModel.ts'
import { contentVersion } from '../git/diffItems.ts'
import { Badge } from '../../../ui/Badge.tsx'
import { Button } from '../../../ui/Button.tsx'
import { Dialog } from '../../../ui/Dialog.tsx'
import { Mono } from '../../../ui/Mono.tsx'

const BASE_CONFLICT_DIFF_OPTIONS = {
  theme: { dark: 'pierre-dark', light: 'pierre-light' },
  diffStyle: 'split',
  hunkSeparators: 'line-info',
  disableFileHeader: true,
} as const

export type FileConflictDialogProps = {
  path: string
  myContent: string
  conflict: FileSaveConflict
  resolving: boolean
  wordWrap?: boolean
  onUseDisk: () => void
  onKeepMine: () => void
  onCancel: () => void
}

/**
 * FileConflictDialog 在保存时检测到磁盘已被外部改动（HTTP 409）后弹出：
 * 左右对比「磁盘最新版本」与「我的未保存版本」，由用户明确二选一。
 */
export function FileConflictDialog(props: FileConflictDialogProps): JSX.Element {
  const { path, myContent, conflict, resolving, wordWrap = true, onUseDisk, onKeepMine, onCancel } = props
  const themeMode = useThemeMode()
  const diffOptions = React.useMemo(
    () => ({
      ...BASE_CONFLICT_DIFF_OPTIONS,
      overflow: wordWrap ? ('wrap' as const) : ('scroll' as const),
      themeType: themeMode,
    }),
    [themeMode, wordWrap],
  )
  const fileName = path.split('/').pop() ?? path
  const isTextConflict = conflict.diskState === 'diskModified'
  const diskText = normalizeToLf(conflict.diskContent ?? '')
  const localText = normalizeToLf(myContent)

  const diffItems = React.useMemo(() => {
    if (!isTextConflict) return []
    const diskFile = { name: path, contents: diskText }
    const localFile = { name: path, contents: localText }
    return [
      {
        id: `conflict:${path}`,
        type: 'diff' as const,
        version: contentVersion(diskFile, localFile),
        fileDiff: parseDiffFromFile(diskFile, localFile, { context: 4 }),
      },
    ]
  }, [diskText, isTextConflict, localText, path])

  return (
    <Dialog
      size="wide"
      title={`保存冲突 · ${fileName}`}
      onClose={resolving ? () => {} : onCancel}
      footer={
        <>
          <Button variant="ghost" onClick={onCancel} disabled={resolving}>
            取消
          </Button>
          <Button variant="secondary" onClick={onUseDisk} disabled={resolving}>
            采用磁盘版本
          </Button>
          <Button variant="primary" onClick={onKeepMine} disabled={resolving}>
            {resolving ? '正在保存…' : '保留我的版本并覆盖'}
          </Button>
        </>
      }
    >
      <div className="cc-file-conflict">
        <div className="cc-file-conflict__banner">
          <div className="cc-inline">
            <Badge tone="warn">{conflictBadgeLabel(conflict.diskState)}</Badge>
            <Mono>{path}</Mono>
          </div>
          <p className="cc-file-conflict__desc">{conflictDescription(conflict)}</p>
        </div>

        {isTextConflict ? (
          <>
            <div className="cc-file-conflict__columns" aria-hidden="true">
              <div className="cc-file-conflict__col cc-file-conflict__col--disk">
                <strong>磁盘最新版本</strong>
                <span className="cc-muted">外部修改后的当前文件内容</span>
              </div>
              <div className="cc-file-conflict__col cc-file-conflict__col--mine">
                <strong>我的未保存版本</strong>
                <span className="cc-muted">你在客户端中编辑的草稿</span>
              </div>
            </div>
            <div className="cc-file-conflict__diff">
              <CodeView items={diffItems} options={diffOptions} className="cc-git-codeview" />
            </div>
          </>
        ) : (
          <div className="cc-file-conflict__cards">
            <section className="cc-file-conflict__card">
              <header className="cc-file-conflict__card-head">
                <strong>磁盘当前状态</strong>
                <Badge tone="bad">{conflictBadgeLabel(conflict.diskState)}</Badge>
              </header>
              <p className="cc-muted">{conflictDiskSummary(conflict)}</p>
            </section>
            <section className="cc-file-conflict__card">
              <header className="cc-file-conflict__card-head">
                <strong>我的未保存版本</strong>
                <span className="cc-muted">{localText.split('\n').length} 行</span>
              </header>
              <pre className="cc-file-conflict__mine-pre">{localText || '（空内容）'}</pre>
            </section>
          </div>
        )}
      </div>
    </Dialog>
  )
}

function conflictBadgeLabel(state: FileSaveConflict['diskState']): string {
  switch (state) {
    case 'diskModified':
      return '外部已修改'
    case 'diskDeleted':
      return '磁盘文件已删除'
    case 'diskBinary':
      return '磁盘已变为二进制'
    case 'diskTooLarge':
      return '磁盘文件已超 2 MiB'
  }
}

function conflictDescription(conflict: FileSaveConflict): string {
  if (conflict.diskState === 'diskModified') {
    return '在你编辑期间，磁盘上的文件已被其他程序修改。下方左侧为磁盘最新版本、右侧为你的未保存版本，请对比后二选一。'
  }
  return '在你编辑期间，磁盘上的文件状态已发生变化。请确认是采用磁盘现状（放弃本地修改），还是用你的版本覆盖写回磁盘。'
}

function conflictDiskSummary(conflict: FileSaveConflict): string {
  switch (conflict.diskState) {
    case 'diskDeleted':
      return '该文件在磁盘上已不存在。若选择「采用磁盘版本」将放弃本地草稿并同步为已删除状态；若选择「保留我的版本并覆盖」将按当前内容重新写回磁盘。'
    case 'diskBinary':
      return `磁盘上的文件已被改写为二进制文件（${formatBytes(conflict.diskSize)}），无法按文本逐行对比。`
    case 'diskTooLarge':
      return `磁盘上的文件已扩大至 ${formatBytes(conflict.diskSize)}，超过 2 MiB 文本预览上限，无法逐行对比。`
    default:
      return ''
  }
}
