import * as React from 'react'
import type { FileEntry } from '../../../api/types.ts'
import type { BackendError } from '../../../backend/errors.ts'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import { Loading } from '../../../ui/Loading.tsx'
import type { FlatTreeNode } from './fileTreeModel.ts'
import { formatBytes } from './fileTreeModel.ts'

export type FileTreePaneProps = {
  nodes: FlatTreeNode[]
  loading: boolean
  error: BackendError | undefined
  selectedPath: string
  includeIgnored: boolean
  onRetryRoot: () => void
  onSelectEntry: (entry: FileEntry) => void
  onRetryDir: (dirPath: string) => void
  onRevealIgnored: () => void
}

/** FileTreePane 是左侧可懒加载展开的只读目录树面板。 */
export function FileTreePane(props: FileTreePaneProps): JSX.Element {
  const {
    nodes,
    loading,
    error,
    selectedPath,
    includeIgnored,
    onRetryRoot,
    onSelectEntry,
    onRetryDir,
    onRevealIgnored,
  } = props

  if (error) {
    return (
      <div className="cc-files-tree__state">
        <ErrorBanner error={error} onRetry={onRetryRoot} />
      </div>
    )
  }
  if (loading && nodes.length === 0) {
    return (
      <div className="cc-files-tree__state">
        <Loading text="正在读取目录…" />
      </div>
    )
  }
  if (nodes.length === 0) {
    return (
      <div className="cc-files-tree__state">
        <EmptyState
          title="目录为空"
          detail={includeIgnored ? '该目录下暂无任何文件或子目录。' : '该目录下暂无可见文件。'}
        />
      </div>
    )
  }

  return (
    <nav className="cc-files-tree" aria-label="目录树">
      <ul className="cc-files-tree__list" role="tree">
        {nodes.map(node => (
          <TreeNodeRow
            key={node.key}
            node={node}
            selectedPath={selectedPath}
            onSelectEntry={onSelectEntry}
            onRetryDir={onRetryDir}
            onRevealIgnored={onRevealIgnored}
          />
        ))}
      </ul>
    </nav>
  )
}

function TreeNodeRow(props: {
  node: FlatTreeNode
  selectedPath: string
  onSelectEntry: (entry: FileEntry) => void
  onRetryDir: (dirPath: string) => void
  onRevealIgnored: () => void
}): JSX.Element {
  const { node, selectedPath, onSelectEntry, onRetryDir, onRevealIgnored } = props
  const indentStyle = { '--cc-tree-depth': node.depth } as React.CSSProperties

  switch (node.kind) {
    case 'loading':
      return (
        <li className="cc-files-tree__meta" style={indentStyle}>
          正在展开…
        </li>
      )
    case 'empty':
      return (
        <li className="cc-files-tree__meta" style={indentStyle}>
          （空目录）
        </li>
      )
    case 'error':
      return (
        <li className="cc-files-tree__meta cc-files-tree__meta--error" style={indentStyle}>
          <span>读取失败：{node.message}</span>
          <button type="button" className="cc-files-tree__link" onClick={() => onRetryDir(node.dirPath)}>
            重试
          </button>
        </li>
      )
    case 'folded':
      return (
        <li className="cc-files-tree__meta" style={indentStyle}>
          <button type="button" className="cc-files-tree__link" onClick={onRevealIgnored}>
            已折叠 {node.count} 个忽略目录 · 显示
          </button>
        </li>
      )
    case 'entry':
      return (
        <EntryRow
          entry={node.entry}
          depthStyle={indentStyle}
          expanded={node.expanded}
          selected={node.entry.path === selectedPath}
          onSelect={onSelectEntry}
        />
      )
  }
}

function EntryRow(props: {
  entry: FileEntry
  depthStyle: React.CSSProperties
  expanded: boolean
  selected: boolean
  onSelect: (entry: FileEntry) => void
}): JSX.Element {
  const { entry, depthStyle, expanded, selected, onSelect } = props
  const isDir = entry.kind === 'dir'
  const classes = [
    'cc-files-tree__row',
    selected ? 'cc-files-tree__row--active' : '',
    entry.ignored ? 'cc-files-tree__row--ignored' : '',
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <li role="treeitem" aria-expanded={isDir ? expanded : undefined} aria-selected={selected}>
      <button
        type="button"
        className={classes}
        style={depthStyle}
        title={entry.path}
        onClick={() => onSelect(entry)}
      >
        <span className="cc-files-tree__caret" aria-hidden="true">
          {isDir ? (expanded ? '▾' : '▸') : ''}
        </span>
        <span className={`cc-files-tree__glyph cc-files-tree__glyph--${entry.kind}`} aria-hidden="true">
          {entryGlyph(entry.kind)}
        </span>
        <span className="cc-files-tree__name">{entry.name}</span>
        {entry.ignored ? <span className="cc-files-tree__tag">忽略</span> : null}
        {entry.kind === 'symlink' ? <span className="cc-files-tree__tag">链接</span> : null}
        {entry.kind === 'submodule' ? <span className="cc-files-tree__tag">子模块</span> : null}
        {entry.kind === 'file' && entry.size !== undefined ? (
          <span className="cc-files-tree__size">{formatBytes(entry.size)}</span>
        ) : null}
      </button>
    </li>
  )
}

function entryGlyph(kind: FileEntry['kind']): string {
  switch (kind) {
    case 'dir':
      return 'D'
    case 'symlink':
      return 'L'
    case 'submodule':
      return 'S'
    default:
      return 'F'
  }
}
