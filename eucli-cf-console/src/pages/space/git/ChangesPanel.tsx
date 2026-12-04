import * as React from 'react'
import type { Call } from '../../../api/methods.ts'
import type { GitWorktreeStatus } from '../../../api/types.ts'
import { useGitData } from '../../../hooks/useGitData.ts'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { DiffFile } from './DiffFile.tsx'

export type ChangesPanelProps = {
  space: string
  call: Call
  target: string
  head: string
  version: number
}

/**
 * ChangesPanel 是当前工作树的未提交改动：已暂存与未暂存两组，逐个文件列出并可展开看 diff。
 *
 * 已暂存是 HEAD 到暂存区，未暂存是暂存区到工作树；未跟踪的文件出现在未暂存里，种类为新增。
 */
export function ChangesPanel(props: ChangesPanelProps): JSX.Element {
  const { space, call, target, head, version } = props
  const status = useGitData<GitWorktreeStatus>(
    () => call('gitview.status', { space, target }),
    [space, target, version].join('|'),
    head !== '',
  )

  if (status.error) return <ErrorBanner error={status.error} onRetry={status.refresh} />
  if (!status.data) return <p className="cc-muted">正在读取工作区状态…</p>
  const data = status.data
  if (data.staged.length === 0 && data.unstaged.length === 0) {
    return <EmptyState title="工作区是干净的" detail="这个分支没有未提交的改动。" />
  }
  return (
    <div className="cc-git-changes">
      <Section
        title="已暂存"
        hint="下一次提交会包含这些改动"
        files={data.staged}
        space={space}
        target={target}
        kind="staged"
      />
      <Section
        title="未暂存"
        hint="工作区相对暂存区的改动，含未跟踪的文件"
        files={data.unstaged}
        space={space}
        target={target}
        kind="unstaged"
      />
    </div>
  )
}

function Section(props: {
  title: string
  hint: string
  files: GitWorktreeStatus['staged']
  space: string
  target: string
  kind: 'staged' | 'unstaged'
}): JSX.Element {
  const { title, hint, files, space, target, kind } = props
  return (
    <section className="cc-git-changes__section">
      <header className="cc-git-changes__head">
        <h3 className="cc-git-changes__title">
          {title}（{files.length}）
        </h3>
        <span className="cc-git-changes__hint">{hint}</span>
      </header>
      {files.length === 0 ? (
        <p className="cc-muted">没有内容</p>
      ) : (
        files.map(file => (
          <DiffFile key={kind + '\u0000' + file.path} space={space} kind={kind} target={target} commit="" change={file} />
        ))
      )}
    </section>
  )
}
