import * as React from 'react'
import type { Call } from '../../../api/methods.ts'
import type { GitWorktreeStatus } from '../../../api/types.ts'
import { useGitData } from '../../../hooks/useGitData.ts'
import { POLL } from '../../../hooks/usePolling.ts'
import { useWindowActive } from '../../../shell/useWindowActive.ts'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { FileDiffList } from './DiffFile.tsx'
import { useFileContents } from './FileDiffView.tsx'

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
  // 工作区里的文件改动不动 .git，服务器不会主动通知，所以在看的时候自己定期问一次。
  // 没人看这个页签就不发请求；窗口不在前台也停。
  const active = useWindowActive()
  const [tick, setTick] = React.useState(0)
  React.useEffect(() => {
    if (head === '' || !active) return
    const timer = setInterval(() => setTick(n => n + 1), POLL.gitStatus)
    return () => clearInterval(timer)
  }, [active, head])

  const status = useGitData<GitWorktreeStatus>(
    () => call('gitview.status', { space, target }),
    [space, target, version, tick].join('|'),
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
        <SectionFiles space={space} target={target} kind={kind} files={files} />
      )}
    </section>
  )
}

/** SectionFiles 取这一组的全部文件内容并渲染；内容一次批量取齐，不逐个发请求。 */
function SectionFiles(props: {
  space: string
  target: string
  kind: 'staged' | 'unstaged'
  files: GitWorktreeStatus['staged']
}): JSX.Element {
  const { space, target, kind, files } = props
  const contents = useFileContents(space, kind, target, '', files)
  return <FileDiffList changes={files} contents={contents.entries} loading={contents.loading} />
}
