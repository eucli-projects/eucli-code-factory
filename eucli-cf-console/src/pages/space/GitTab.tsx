import * as React from 'react'
import type { Call } from '../../api/methods.ts'
import type { GitTarget } from '../../api/types.ts'
import { useGitData, useGitVersion } from '../../hooks/useGitData.ts'
import { shortCommit } from '../../format.ts'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../ui/ErrorBanner.tsx'
import { Loading } from '../../ui/Loading.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { Segmented } from '../../ui/Segmented.tsx'
import { ChangesPanel } from './git/ChangesPanel.tsx'
import { CommitDetailPanel, HistoryPanel } from './git/HistoryPanel.tsx'
import type { Selection } from './git/HistoryPanel.tsx'

export type GitTabProps = {
  space: string
  call: Call
}

type Mode = 'changes' | 'history'

/**
 * GitTab 是 Git 视图：左边选分支与看提交历史，右边看选中提交的改动或当前工作区的未提交改动。
 *
 * 版本号在这里统一订阅，左右两边共用：分支上有新提交、暂存或改动时两边一起更新。
 * 全部只读，不提供任何提交、暂存、切换分支的操作。
 */
export function GitTab(props: GitTabProps): JSX.Element {
  const { space, call } = props
  const targets = useGitData(() => call('gitview.targets', { space }), 'targets:' + space)
  const [target, setTarget] = React.useState('')
  const [mode, setMode] = React.useState<Mode>('changes')
  const [selection, setSelection] = React.useState<Selection>({ commit: '', file: '' })

  const list = targets.data?.targets ?? []
  // 默认看主分支；选中的目标消失（如分支退役）时退回列表第一个。
  const current = list.find(item => item.name === target) ?? list.find(item => item.main) ?? list[0]

  React.useEffect(() => {
    if (list.length > 0 && !list.some(item => item.name === target)) setTarget(list[0].name)
  }, [list, target])

  const head = current?.head ?? ''
  const version = useGitVersion(call, space, current?.name ?? '', head !== '')

  // 换目标时清掉上一次的选择：它未必属于新分支。
  React.useEffect(() => {
    setSelection({ commit: '', file: '' })
  }, [space, current?.name])

  if (targets.error) return <ErrorBanner error={targets.error} onRetry={targets.refresh} />
  if (targets.loading && list.length === 0) return <Loading />
  if (!current) return <EmptyState title="没有可查看的分支" detail="开发空间里还没有主分支与已登记的分支。" />

  return (
    <div className="cc-git">
      <aside className="cc-git__side">
        <label className="cc-git__picker">
          <span>分支</span>
          <select value={current.name} onChange={event => setTarget(event.target.value)}>
            {list.map(item => (
              <option key={item.name} value={item.name}>
                {item.main ? `${item.name}（主分支）` : item.name}
                {item.problem ? ' · 不可查看' : ''}
              </option>
            ))}
          </select>
        </label>
        <Segmented
          ariaLabel="查看内容"
          options={[
            { value: 'changes', label: '未提交改动' },
            { value: 'history', label: '提交历史' },
          ]}
          value={mode}
          onChange={value => setMode(value as Mode)}
        />
        {current.problem ? (
          <p className="cc-git__problem" role="alert">
            这个目标当前不可查看：{current.problem}
          </p>
        ) : null}
        {mode === 'history' ? (
          <HistoryPanel
            space={space}
            target={current.name}
            version={version}
            selection={selection}
            onSelect={setSelection}
          />
        ) : (
          <TargetSummary target={current} />
        )}
      </aside>
      <div className="cc-git__main">
        {mode === 'history' ? (
          <CommitDetailPanel space={space} target={current.name} commit={selection.commit} file={selection.file} />
        ) : (
          <ChangesPanel space={space} call={call} target={current.name} head={head} version={version} />
        )}
      </div>
    </div>
  )
}

/** TargetSummary 是「未提交改动」模式下目标的摘要：当前提交与工作树路径。 */
function TargetSummary(props: { target: GitTarget }): JSX.Element {
  const { target } = props
  return (
    <dl className="cc-git__summary">
      <dt>当前提交</dt>
      <dd>{target.head ? <Mono>{shortCommit(target.head)}</Mono> : <span className="cc-muted">尚无提交</span>}</dd>
      <dt>工作树</dt>
      <dd>
        <Mono>{target.worktree}</Mono>
      </dd>
    </dl>
  )
}
