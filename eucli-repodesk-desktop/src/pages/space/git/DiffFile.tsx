import * as React from 'react'
import { CodeView } from '@pierre/diffs/react'
import type { GitFileChange } from '../../../api/types.ts'
import { useThemeMode } from '../../../theme/index.ts'
import { Segmented } from '../../../ui/Segmented.tsx'
import { type CodeViewDiffEntry, buildCodeViewDiffItems } from './diffItems.ts'
import {
  DIFF_LAYOUT_OPTIONS,
  type DiffLayoutMode,
  projectDiffSide,
} from './diffLayoutModel.ts'
import { FileRow } from './FileDiffView.tsx'
import type { FileEntry } from './FileDiffView.tsx'

const BASE_DIFF_OPTIONS = {
  theme: { dark: 'pierre-dark', light: 'pierre-light' },
  hunkSeparators: 'line-info',
  disableFileHeader: true,
} as const

export type FileDiffListProps = {
  changes: GitFileChange[]
  contents: Map<string, FileEntry>
  loading: boolean
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
}

/**
 * FileDiffList 渲染单个或一组文件的 Diff 视图：
 * - 支持三种对比排布：行内统一（默认）、上下分栏（上旧下新）、左右分栏（左旧右新）；
 * - 支持真实软折行开关（保持原始行号不变），并与颜色主题明暗模式自动同步。
 */
export function FileDiffList(props: FileDiffListProps): JSX.Element {
  const {
    changes,
    contents,
    loading,
    diffLayout,
    wordWrap,
    onChangeDiffLayout,
    onToggleWordWrap,
  } = props
  const themeMode = useThemeMode()
  const overflow: 'wrap' | 'scroll' = wordWrap ? 'wrap' : 'scroll'

  const items = React.useMemo(() => buildCodeViewDiffItems(changes, contents), [changes, contents])

  const notes = changes.filter(change => {
    const entry = contents.get(change.path)
    if (!entry) return false
    return Boolean(entry.error) || !entry.before || !entry.after
  })

  const singleChange = changes.length === 1 ? changes[0] : undefined
  const showToolbar = changes.length > 0

  return (
    <div className="cc-git-filelist-body" data-diff-layout={diffLayout} data-word-wrap={wordWrap ? 'true' : 'false'}>
      {showToolbar ? (
        <DiffViewToolbar
          change={singleChange}
          diffLayout={diffLayout}
          wordWrap={wordWrap}
          onChangeDiffLayout={onChangeDiffLayout}
          onToggleWordWrap={onToggleWordWrap}
        />
      ) : null}

      {loading && items.length === 0 ? (
        <p className="cc-git-diff__note">读取文件内容…</p>
      ) : items.length > 0 ? (
        diffLayout === 'stacked' ? (
          <StackedDiffView items={items} overflow={overflow} themeMode={themeMode} />
        ) : (
          <SingleModeDiffView
            items={items}
            diffStyle={diffLayout}
            overflow={overflow}
            themeMode={themeMode}
          />
        )
      ) : null}

      {notes.map(change => {
        const entry = contents.get(change.path)
        const note = entry?.error ?? (entry ? '这个文件没有可显示的内容' : '读取文件内容…')
        return (
          <div className="cc-git-diff" key={change.path}>
            {!singleChange ? <FileRow change={change} /> : null}
            <p className="cc-git-diff__note">{note}</p>
          </div>
        )
      })}
    </div>
  )
}

function DiffViewToolbar(props: {
  change: GitFileChange | undefined
  diffLayout: DiffLayoutMode
  wordWrap: boolean
  onChangeDiffLayout: (layout: DiffLayoutMode) => void
  onToggleWordWrap: (wrap: boolean) => void
}): JSX.Element {
  const { change, diffLayout, wordWrap, onChangeDiffLayout, onToggleWordWrap } = props
  return (
    <div className="cc-git-diff-toolbar">
      <div className="cc-git-diff-toolbar__file">
        {change ? <FileRow change={change} /> : <span className="cc-muted">差异对比</span>}
      </div>
      <div className="cc-git-diff-toolbar__controls">
        <Segmented
          ariaLabel="Diff 对比布局"
          options={DIFF_LAYOUT_OPTIONS}
          value={diffLayout}
          onChange={value => onChangeDiffLayout(value as DiffLayoutMode)}
        />
        <button
          type="button"
          className={`cc-wrap-toggle${wordWrap ? ' cc-wrap-toggle--active' : ''}`}
          aria-pressed={wordWrap}
          title={wordWrap ? '当前已开启自动折行（保持原行号），点击关闭' : '点击开启自动折行（保持原行号）'}
          onClick={() => onToggleWordWrap(!wordWrap)}
        >
          自动折行
        </button>
      </div>
    </div>
  )
}

function SingleModeDiffView(props: {
  items: CodeViewDiffEntry[]
  diffStyle: 'unified' | 'split'
  overflow: 'wrap' | 'scroll'
  themeMode: 'light' | 'dark'
}): JSX.Element {
  const { items, diffStyle, overflow, themeMode } = props
  const options = React.useMemo(
    () => ({ ...BASE_DIFF_OPTIONS, diffStyle, overflow, themeType: themeMode }),
    [diffStyle, overflow, themeMode],
  )
  return (
    <CodeView
      key={`${diffStyle}:${overflow}`}
      items={items}
      options={options}
      className="cc-git-codeview"
    />
  )
}

function projectItemsForSide(
  items: readonly CodeViewDiffEntry[],
  side: 'old' | 'new',
): CodeViewDiffEntry[] {
  const out: CodeViewDiffEntry[] = []
  for (const item of items) {
    const projected = projectDiffSide(item.fileDiff, side)
    if (!projected) continue
    out.push({
      id: `${item.id}:side-${side}`,
      type: 'diff',
      version: item.version,
      fileDiff: projected,
    })
  }
  return out
}

function StackedDiffView(props: {
  items: CodeViewDiffEntry[]
  overflow: 'wrap' | 'scroll'
  themeMode: 'light' | 'dark'
}): JSX.Element {
  const { items, overflow, themeMode } = props
  const options = React.useMemo(
    () => ({ ...BASE_DIFF_OPTIONS, diffStyle: 'unified' as const, overflow, themeType: themeMode }),
    [overflow, themeMode],
  )
  const oldItems = React.useMemo(() => projectItemsForSide(items, 'old'), [items])
  const newItems = React.useMemo(() => projectItemsForSide(items, 'new'), [items])

  return (
    <div className="cc-git-stacked">
      <section className="cc-git-stacked__pane" data-diff-pane="old" aria-label="变更前旧版本">
        <header className="cc-git-stacked__head cc-git-stacked__head--old">
          <span>变更前 · 旧版本</span>
        </header>
        {oldItems.length > 0 ? (
          <CodeView
            key={`stacked-old:${overflow}`}
            items={oldItems}
            options={options}
            className="cc-git-codeview cc-git-codeview--stacked"
          />
        ) : (
          <p className="cc-git-diff__note">新增文件，变更前不存在旧版本。</p>
        )}
      </section>

      <section className="cc-git-stacked__pane" data-diff-pane="new" aria-label="变更后新版本">
        <header className="cc-git-stacked__head cc-git-stacked__head--new">
          <span>变更后 · 新版本</span>
        </header>
        {newItems.length > 0 ? (
          <CodeView
            key={`stacked-new:${overflow}`}
            items={newItems}
            options={options}
            className="cc-git-codeview cc-git-codeview--stacked"
          />
        ) : (
          <p className="cc-git-diff__note">已删除文件，变更后不存在新版本。</p>
        )}
      </section>
    </div>
  )
}
