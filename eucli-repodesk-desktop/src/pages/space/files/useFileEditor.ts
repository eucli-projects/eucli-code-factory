import * as React from 'react'
import type { Call } from '../../../api/methods.ts'
import type { FilePreview, FileSaveConflict, FileScope } from '../../../api/types.ts'
import { useToast } from '../../../ui/Toast.tsx'
import type { EditSession, LineEnding } from './fileEditorModel.ts'
import {
  buildEditFileKey,
  buildSaveParams,
  hasExternalDiskChange,
  isPreviewEditable,
  isSessionDirty,
  normalizeToLf,
  updateEditSession,
} from './fileEditorModel.ts'

export type ConflictModalState = {
  fileKey: string
  repo: string | undefined
  scope: FileScope
  target: string | undefined
  path: string
  eol: LineEnding
  myContent: string
  conflict: FileSaveConflict
}

export type UseFileEditorArgs = {
  space: string
  repo: string | undefined
  scope: FileScope
  target: string | undefined
  viewValue: string
  selectedPath: string
  preview: FilePreview | undefined
  call: Call
  onPreviewSaved: (saved: FilePreview) => void
  onRefreshPreview: () => void
  onDirectoryChanged?: () => void
  onDirtyChange?: (dirty: boolean) => void
}

/**
 * useFileEditor 封装单文件编辑草稿、Ctrl+S 保存与 409 版本冲突二选一流程（零 useEffect）。
 */
export function useFileEditor(args: UseFileEditorArgs) {
  const {
    space,
    repo,
    scope,
    target,
    viewValue,
    selectedPath,
    preview,
    call,
    onPreviewSaved,
    onRefreshPreview,
    onDirectoryChanged,
    onDirtyChange,
  } = args
  const toast = useToast()
  const [session, setSession] = React.useState<EditSession | null>(null)
  const [saving, setSaving] = React.useState(false)
  const [conflict, setConflict] = React.useState<ConflictModalState | null>(null)

  const fileKey = buildEditFileKey(space, viewValue, selectedPath)
  const currentSession = session && session.fileKey === fileKey ? session : null
  const isDirty = isSessionDirty(session, fileKey)
  const editable = isPreviewEditable(preview) && preview?.path === selectedPath
  const diskChanged = hasExternalDiskChange(session, fileKey, selectedPath, preview)
  const editorText = currentSession
    ? currentSession.draft
    : preview?.path === selectedPath && preview.entryKind === 'file' && preview.content.kind === 'text'
      ? normalizeToLf(preview.content.text ?? '')
      : ''

  const setSessionWithNotify = React.useCallback(
    (next: EditSession | null) => {
      setSession(next)
      onDirtyChange?.(next !== null)
    },
    [onDirtyChange],
  )

  const resetEditor = React.useCallback(() => {
    setSessionWithNotify(null)
    setConflict(null)
  }, [setSessionWithNotify])

  const handleDraftChange = React.useCallback(
    (nextText: string) => {
      const next = updateEditSession(session, fileKey, preview, nextText)
      setSessionWithNotify(next)
    },
    [fileKey, preview, session, setSessionWithNotify],
  )

  const handleDiscard = React.useCallback(() => {
    resetEditor()
    onRefreshPreview()
    toast.info('已撤销未保存修改')
  }, [onRefreshPreview, resetEditor, toast])

  const executeSave = React.useCallback(
    async (
      params: ReturnType<typeof buildSaveParams>,
      meta: {
        fileKey: string
        repo: string | undefined
        scope: FileScope
        target: string | undefined
        path: string
        eol: LineEnding
        draft: string
      },
      fromConflict: boolean,
    ) => {
      setSaving(true)
      try {
        const res = await call('files.save', params)
        if (res.status === 'saved' && res.file) {
          onPreviewSaved(res.file)
          setSessionWithNotify(null)
          setConflict(null)
          onDirectoryChanged?.()
          toast.success(fromConflict ? '已覆盖保存你的版本' : '已保存', meta.path)
          return
        }
        if (res.status === 'conflict' && res.conflict) {
          setConflict({
            fileKey: meta.fileKey,
            repo: meta.repo,
            scope: meta.scope,
            target: meta.target,
            path: meta.path,
            eol: meta.eol,
            myContent: meta.draft,
            conflict: res.conflict,
          })
          if (fromConflict) {
            toast.info('磁盘文件再次发生变动，已刷新版本对比')
          }
          return
        }
        toast.error(new Error('服务器返回了未知的保存结果'), '保存文件失败')
      } catch (failure) {
        toast.error(failure, '保存文件失败')
      } finally {
        setSaving(false)
      }
    },
    [call, onDirectoryChanged, onPreviewSaved, setSessionWithNotify, toast],
  )

  const handleSave = React.useCallback(() => {
    if (saving || !currentSession || !selectedPath) return
    const params = buildSaveParams({
      space,
      repo,
      scope,
      target,
      path: selectedPath,
      draft: currentSession.draft,
      eol: currentSession.eol,
      expectedHash: currentSession.baseHash,
    })
    void executeSave(
      params,
      {
        fileKey,
        repo,
        scope,
        target,
        path: selectedPath,
        eol: currentSession.eol,
        draft: currentSession.draft,
      },
      false,
    )
  }, [currentSession, executeSave, fileKey, repo, saving, scope, selectedPath, space, target])

  const handleUseDisk = React.useCallback(() => {
    const path = conflict?.path ?? selectedPath
    resetEditor()
    onRefreshPreview()
    toast.info('已采用磁盘最新版本', path)
  }, [conflict, onRefreshPreview, resetEditor, selectedPath, toast])

  const handleKeepMine = React.useCallback(() => {
    if (saving || !conflict) return
    const useHash = conflict.conflict.diskState === 'diskModified' && Boolean(conflict.conflict.diskHash)
    const params = buildSaveParams({
      space,
      repo: conflict.repo,
      scope: conflict.scope,
      target: conflict.target,
      path: conflict.path,
      draft: conflict.myContent,
      eol: conflict.eol,
      expectedHash: useHash ? conflict.conflict.diskHash : undefined,
      force: !useHash,
    })
    void executeSave(
      params,
      {
        fileKey: conflict.fileKey,
        repo: conflict.repo,
        scope: conflict.scope,
        target: conflict.target,
        path: conflict.path,
        eol: conflict.eol,
        draft: conflict.myContent,
      },
      true,
    )
  }, [conflict, executeSave, saving, space])

  const handleCancelConflict = React.useCallback(() => {
    if (!saving) setConflict(null)
  }, [saving])

  return {
    editable,
    editorText,
    isDirty,
    diskChanged,
    saving,
    conflict,
    handleDraftChange,
    handleSave,
    handleDiscard,
    handleUseDisk,
    handleKeepMine,
    handleCancelConflict,
    resetEditor,
  }
}
