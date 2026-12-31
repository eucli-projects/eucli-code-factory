import * as React from 'react'
import type { FileEntry } from '../../../api/types.ts'
import type { BackendError } from '../../../backend/errors.ts'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { ErrorBanner } from '../../../ui/ErrorBanner.tsx'
import {
  IconArrowLeft,
  IconArrowRight,
  IconChevronDown,
  IconChevronRight,
} from '../../../ui/Icons.tsx'
import { Loading } from '../../../ui/Loading.tsx'
import { FileEntryIcon } from './FileEntryIcon.tsx'
import type { DrilldownNavState } from './fileDrilldownModel.ts'
import { currentDirLabel, drilldownTrail } from './fileDrilldownModel.ts'
import { formatBytes } from './fileTreeModel.ts'

export type FileDrilldownPaneProps = {
  nav: DrilldownNavState
  rootLabel: string
  entries: FileEntry[]
  loading: boolean
  errorMessage?: string
  rootError?: BackendError
  selectedPath: string
  includeIgnored: boolean
  onNavigateDir: (dirPath: string) => void
  onBack: () => void
  onForward: () => void
  onRetry: () => void
  onSelectFile: (entry: FileEntry) => void
}

/**
 * FileDrilldownPane 提供侧边栏风格的层级下钻浏览方式：
 * 顶部承载「后退 / 前进 + 祖先路径下拉面包屑」，下方平铺展示当前所在目录的直接子项，
 * 点击文件夹直接下钻进入下一级，点击文件在右侧预览或编辑。
 */
export function FileDrilldownPane(props: FileDrilldownPaneProps): JSX.Element {
  const {
    nav,
    rootLabel,
    entries,
    loading,
    errorMessage,
    rootError,
    selectedPath,
    includeIgnored,
    onNavigateDir,
    onBack,
    onForward,
    onRetry,
    onSelectFile,
  } = props

  return (
    <div className="cc-drilldown">
      <DrilldownNavBar
        nav={nav}
        rootLabel={rootLabel}
        onNavigateDir={onNavigateDir}
        onBack={onBack}
        onForward={onForward}
      />
      <DrilldownBody
        hasParentDir={nav.currentDir !== ''}
        entries={entries}
        loading={loading}
        errorMessage={errorMessage}
        rootError={rootError}
        selectedPath={selectedPath}
        includeIgnored={includeIgnored}
        onRetry={onRetry}
        onNavigateDir={onNavigateDir}
        onSelectFile={onSelectFile}
      />
    </div>
  )
}

function DrilldownNavBar(props: {
  nav: DrilldownNavState
  rootLabel: string
  onNavigateDir: (dirPath: string) => void
  onBack: () => void
  onForward: () => void
}): JSX.Element {
  const { nav, rootLabel, onNavigateDir, onBack, onForward } = props
  const [menuOpen, setMenuOpen] = React.useState(false)
  const canGoBack = nav.back.length > 0
  const canGoForward = nav.forward.length > 0
  const title = currentDirLabel(nav.currentDir, rootLabel)
  const trail = React.useMemo(() => drilldownTrail(nav.currentDir, rootLabel), [nav.currentDir, rootLabel])

  const handleKeyDown = (event: React.KeyboardEvent<HTMLDivElement>): void => {
    if (event.key === 'Escape' && menuOpen) {
      event.stopPropagation()
      setMenuOpen(false)
    }
  }

  return (
    <div className="cc-drilldown-nav" onKeyDown={handleKeyDown}>
      <button
        type="button"
        className="cc-drilldown-nav__btn"
        aria-label="后退"
        title="后退"
        disabled={!canGoBack}
        onClick={() => {
          setMenuOpen(false)
          onBack()
        }}
      >
        <IconArrowLeft size={14} />
      </button>
      <button
        type="button"
        className="cc-drilldown-nav__btn"
        aria-label="前进"
        title="前进"
        disabled={!canGoForward}
        onClick={() => {
          setMenuOpen(false)
          onForward()
        }}
      >
        <IconArrowRight size={14} />
      </button>

      <div className="cc-drilldown-crumb-wrap">
        <button
          type="button"
          className={`cc-drilldown-crumb${menuOpen ? ' cc-drilldown-crumb--open' : ''}`}
          aria-label="目录路径"
          aria-haspopup="menu"
          aria-expanded={menuOpen}
          title={nav.currentDir || rootLabel}
          onClick={() => setMenuOpen(open => !open)}
        >
          <span className="cc-drilldown-crumb__label">{title}</span>
          <IconChevronDown size={14} className="cc-drilldown-crumb__caret" />
        </button>

        {menuOpen ? (
          <>
            <div className="cc-drilldown-backdrop" aria-hidden="true" onClick={() => setMenuOpen(false)} />
            <div className="cc-drilldown-menu" role="menu" aria-label="祖先目录路径">
              {trail.map(item => (
                <button
                  key={item.path || '__root__'}
                  type="button"
                  role="menuitem"
                  className={`cc-drilldown-menu__item${item.isCurrent ? ' cc-drilldown-menu__item--current' : ''}`}
                  title={item.path || rootLabel}
                  onClick={() => {
                    setMenuOpen(false)
                    if (!item.isCurrent) onNavigateDir(item.path)
                  }}
                >
                  <FileEntryIcon
                    name={item.path ? item.label : ''}
                    kind="dir"
                    expanded={item.isCurrent}
                    size={16}
                    className="cc-drilldown-menu__icon"
                  />
                  <span className="cc-drilldown-menu__label">{item.label}</span>
                </button>
              ))}
            </div>
          </>
        ) : null}
      </div>
    </div>
  )
}

function DrilldownBody(props: {
  hasParentDir: boolean
  entries: FileEntry[]
  loading: boolean
  errorMessage?: string
  rootError?: BackendError
  selectedPath: string
  includeIgnored: boolean
  onRetry: () => void
  onNavigateDir: (dirPath: string) => void
  onSelectFile: (entry: FileEntry) => void
}): JSX.Element {
  const {
    hasParentDir,
    entries,
    loading,
    errorMessage,
    rootError,
    selectedPath,
    includeIgnored,
    onRetry,
    onNavigateDir,
    onSelectFile,
  } = props

  if (rootError) {
    return (
      <div className="cc-files-tree__state">
        <ErrorBanner error={rootError} onRetry={onRetry} />
      </div>
    )
  }
  if (errorMessage) {
    return (
      <div className="cc-files-tree__state">
        <div className="cc-files-tree__meta cc-files-tree__meta--error">
          <span>读取失败：{errorMessage}</span>
          <button type="button" className="cc-files-tree__link" onClick={onRetry}>
            重试
          </button>
          {hasParentDir ? (
            <button type="button" className="cc-files-tree__link" onClick={() => onNavigateDir('')}>
              回到根目录
            </button>
          ) : null}
        </div>
      </div>
    )
  }
  if (loading && entries.length === 0) {
    return (
      <div className="cc-files-tree__state">
        <Loading text="正在读取目录…" />
      </div>
    )
  }
  if (entries.length === 0) {
    return (
      <div className="cc-files-tree__state">
        <EmptyState
          title="当前目录为空"
          detail={includeIgnored ? '该目录下暂无任何文件或子目录。' : '该目录下暂无可见文件。'}
        />
      </div>
    )
  }

  return (
    <nav className="cc-drilldown-body" aria-label="当前目录内容">
      <ul className="cc-drilldown-list">
        {entries.map(entry => (
          <DrilldownRow
            key={entry.path}
            entry={entry}
            selected={entry.path === selectedPath}
            onNavigateDir={onNavigateDir}
            onSelectFile={onSelectFile}
          />
        ))}
      </ul>
    </nav>
  )
}

function DrilldownRow(props: {
  entry: FileEntry
  selected: boolean
  onNavigateDir: (dirPath: string) => void
  onSelectFile: (entry: FileEntry) => void
}): JSX.Element {
  const { entry, selected, onNavigateDir, onSelectFile } = props
  const isDir = entry.kind === 'dir'
  const classes = [
    'cc-drilldown-row',
    selected ? 'cc-drilldown-row--active' : '',
    entry.ignored ? 'cc-drilldown-row--ignored' : '',
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <li>
      <button
        type="button"
        className={classes}
        title={entry.path}
        onClick={() => (isDir ? onNavigateDir(entry.path) : onSelectFile(entry))}
      >
        <FileEntryIcon
          name={entry.name}
          kind={entry.kind}
          size={17}
          className="cc-drilldown-row__icon"
        />
        <span className="cc-drilldown-row__name">{entry.name}</span>
        {entry.ignored ? <span className="cc-files-tree__tag">忽略</span> : null}
        {entry.kind === 'symlink' ? <span className="cc-files-tree__tag">链接</span> : null}
        {entry.kind === 'submodule' ? <span className="cc-files-tree__tag">子模块</span> : null}
        {isDir ? (
          <IconChevronRight size={14} className="cc-drilldown-row__chevron" />
        ) : entry.kind === 'file' && entry.size !== undefined ? (
          <span className="cc-files-tree__size">{formatBytes(entry.size)}</span>
        ) : null}
      </button>
    </li>
  )
}
