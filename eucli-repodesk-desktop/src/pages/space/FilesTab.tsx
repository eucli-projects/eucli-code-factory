import * as React from 'react'
import type { Call } from '../../api/methods.ts'
import type { FileEntry, FileScope, Status } from '../../api/types.ts'
import { toBackendError } from '../../backend/errors.ts'
import { shortCommit, spaceRootLabel } from '../../format.ts'
import { useFileVersion, useGitData } from '../../hooks/useGitData.ts'
import { Badge } from '../../ui/Badge.tsx'
import { Button } from '../../ui/Button.tsx'
import { useConfirm } from '../../ui/Confirm.tsx'
import { EmptyState } from '../../ui/EmptyState.tsx'
import { Mono } from '../../ui/Mono.tsx'
import { Segmented } from '../../ui/Segmented.tsx'
import { Switch } from '../../ui/Switch.tsx'
import { useToast } from '../../ui/Toast.tsx'
import { FileConflictDialog } from './files/FileConflictDialog.tsx'
import { FileDrilldownPane } from './files/FileDrilldownPane.tsx'
import {
  type DrilldownNavState,
  type FileBrowseMode,
  createDrilldownNav,
  goBackDrilldown,
  goForwardDrilldown,
  loadFileBrowseMode,
  navigateDrilldown,
  parentDirOf,
  saveFileBrowseMode,
} from './files/fileDrilldownModel.ts'
import { FilePreviewPane } from './files/FilePreviewPane.tsx'
import { FileTreePane } from './files/FileTreePane.tsx'
import type { DirectoryState, FileViewChoice } from './files/fileTreeModel.ts'
import {
  breadcrumbSegments,
  buildViewOptions,
  decodeViewChoice,
  flattenTree,
  resolveActiveOption,
} from './files/fileTreeModel.ts'
import { useFileEditor } from './files/useFileEditor.ts'
import { SpaceWorkspaceLayout } from './SpaceShell.tsx'

export type FilesTabProps = {
  space: string
  status: Status | undefined
  call: Call
  initialRepo?: string
  initialTarget?: string
  onDirectoryChanged?: () => void
  onDirtyChange?: (dirty: boolean) => void
  sidebarHeader: React.ReactNode
  banners?: React.ReactNode
}

const BROWSE_MODE_OPTIONS: { value: FileBrowseMode; label: string }[] = [
  { value: 'tree', label: '树状' },
  { value: 'drilldown', label: '层级' },
]

/**
 * FilesTab 提供目录树浏览、HyperCortex 风格层级下钻浏览、实时文件预览与轻量文本编辑（Ctrl+S 保存及外部修改冲突二选一）：
 * 视图选择、忽略目录开关、刷新与路径面包屑全部归入仓库左侧侧边栏，右侧全高呈现目录面板与编辑区。
 */
export function FilesTab(props: FilesTabProps): JSX.Element {
  const { space, status, call, initialRepo, initialTarget, onDirectoryChanged, onDirtyChange, sidebarHeader, banners } = props
  const toast = useToast()
  const confirm = useConfirm()

  const [choice, setChoice] = React.useState<FileViewChoice>(() =>
    initialTarget ? { scope: 'target', repo: initialRepo ?? '', target: initialTarget } : { scope: 'space', repo: '', target: '' },
  )
  const [browseMode, setBrowseMode] = React.useState<FileBrowseMode>(() => loadFileBrowseMode())
  const [drilldownNav, setDrilldownNav] = React.useState<DrilldownNavState>(() => createDrilldownNav())
  const [includeIgnored, setIncludeIgnored] = React.useState(false)
  const [refreshSeq, setRefreshSeq] = React.useState(0)
  const [selectedPath, setSelectedPath] = React.useState('')
  const [expanded, setExpanded] = React.useState<Set<string>>(() => new Set())
  const [subDirs, setSubDirs] = React.useState<Map<string, DirectoryState>>(() => new Map())
  const genRef = React.useRef(0)

  const options = React.useMemo(() => buildViewOptions(status), [status])
  const active = resolveActiveOption(options, choice)
  const repoArg = active.scope === 'target' ? active.repo || undefined : undefined
  const targetArg = active.scope === 'target' ? active.target : undefined

  const fetchDir = React.useCallback(
    (
      dirPath: string,
      scope: FileScope,
      repo: string,
      target: string,
      showIgnored: boolean,
      gen: number,
      silent = false,
    ) => {
      if (!silent) {
        setSubDirs(prev => {
          const next = new Map(prev)
          next.set(dirPath, {
            entries: prev.get(dirPath)?.entries ?? [],
            hiddenIgnoredCount: prev.get(dirPath)?.hiddenIgnoredCount ?? 0,
            loading: true,
          })
          return next
        })
      }
      void (async () => {
        try {
          const result = await call('files.tree', {
            space,
            repo: scope === 'target' ? repo || undefined : undefined,
            scope,
            target: scope === 'target' ? target : undefined,
            path: dirPath,
            includeIgnored: showIgnored,
          })
          if (genRef.current !== gen) return
          setSubDirs(prev => {
            const next = new Map(prev)
            next.set(dirPath, {
              entries: result.entries,
              hiddenIgnoredCount: result.hiddenIgnoredCount,
              loading: false,
            })
            return next
          })
        } catch (failure) {
          if (genRef.current !== gen) return
          const err = toBackendError(failure)
          setSubDirs(prev => {
            const next = new Map(prev)
            next.set(dirPath, {
              entries: [],
              hiddenIgnoredCount: 0,
              loading: false,
              error: err.message,
            })
            return next
          })
        }
      })()
    },
    [call, space],
  )

  const reloadExpanded = React.useCallback(
    (nextIncludeIgnored: boolean, nextGen: number, silent = false): void => {
      if (!silent) setSubDirs(new Map())
      const dirsToReload = new Set<string>(expanded)
      if (drilldownNav.currentDir) dirsToReload.add(drilldownNav.currentDir)
      for (const dirPath of dirsToReload) {
        fetchDir(dirPath, active.scope, active.repo, active.target, nextIncludeIgnored, nextGen, silent)
      }
    },
    [active.repo, active.scope, active.target, drilldownNav.currentDir, expanded, fetchDir],
  )

  const handleLiveChange = React.useCallback(() => {
    const nextGen = ++genRef.current
    reloadExpanded(includeIgnored, nextGen, true)
    onDirectoryChanged?.()
  }, [includeIgnored, onDirectoryChanged, reloadExpanded])

  const fileVersion = useFileVersion(
    call,
    space,
    repoArg,
    active.scope,
    targetArg,
    active.viewable && active.source === 'disk',
    handleLiveChange,
  )

  const rootKey = [space, active.value, includeIgnored ? '1' : '0', refreshSeq, fileVersion].join('\u0000')
  const rootTree = useGitData(
    () =>
      call('files.tree', {
        space,
        repo: repoArg,
        scope: active.scope,
        target: targetArg,
        path: '',
        includeIgnored,
      }),
    rootKey,
    active.viewable,
  )

  const previewKey = [space, active.value, selectedPath, refreshSeq, fileVersion].join('\u0000')
  const preview = useGitData(
    () =>
      call('files.content', {
        space,
        repo: repoArg,
        scope: active.scope,
        target: targetArg,
        path: selectedPath,
      }),
    previewKey,
    active.viewable && selectedPath !== '',
  )

  const handleRefresh = React.useCallback((): void => {
    const nextGen = ++genRef.current
    setRefreshSeq(n => n + 1)
    reloadExpanded(includeIgnored, nextGen, true)
    onDirectoryChanged?.()
  }, [includeIgnored, onDirectoryChanged, reloadExpanded])

  const editor = useFileEditor({
    space,
    repo: repoArg,
    scope: active.scope,
    target: targetArg,
    viewValue: active.value,
    selectedPath,
    preview: preview.data,
    call,
    onPreviewSaved: saved => {
      preview.mutate(saved)
      handleRefresh()
    },
    onRefreshPreview: preview.refresh,
    onDirectoryChanged,
    onDirtyChange,
  })

  const runWithDirtyGuard = (action: () => void): void => {
    if (!editor.isDirty) {
      action()
      return
    }
    void confirm({
      title: '放弃未保存的改动？',
      message: `文件 ${selectedPath} 还有未保存的编辑内容，切换后将丢弃这些改动。`,
      confirmLabel: '放弃并切换',
      danger: true,
    }).then(ok => {
      if (!ok) return
      editor.resetEditor()
      action()
    })
  }

  const handleSelectView = (value: string): void => {
    if (value === active.value) return
    runWithDirtyGuard(() => {
      genRef.current += 1
      setChoice(decodeViewChoice(value))
      setSelectedPath('')
      setExpanded(new Set())
      setSubDirs(new Map())
      setDrilldownNav(createDrilldownNav())
    })
  }

  const handleToggleIgnored = (nextValue: boolean): void => {
    const nextGen = ++genRef.current
    setIncludeIgnored(nextValue)
    reloadExpanded(nextValue, nextGen)
  }

  const ensureDirLoaded = (dirPath: string): void => {
    if (!dirPath) return
    const existing = subDirs.get(dirPath)
    if (!existing || existing.error) {
      fetchDir(dirPath, active.scope, active.repo, active.target, includeIgnored, genRef.current)
    }
  }

  const handleSelectFile = (entry: FileEntry): void => {
    if (entry.path === selectedPath) return
    runWithDirtyGuard(() => setSelectedPath(entry.path))
  }

  const handleSelectEntry = (entry: FileEntry): void => {
    if (entry.kind !== 'dir') {
      handleSelectFile(entry)
      return
    }
    const isOpen = expanded.has(entry.path)
    const nextExpanded = new Set(expanded)
    if (isOpen) {
      nextExpanded.delete(entry.path)
      setExpanded(nextExpanded)
      return
    }
    nextExpanded.add(entry.path)
    setExpanded(nextExpanded)
    ensureDirLoaded(entry.path)
  }

  const handleDrilldownNavigate = (dirPath: string): void => {
    const next = navigateDrilldown(drilldownNav, dirPath)
    setDrilldownNav(next)
    ensureDirLoaded(next.currentDir)
  }

  const handleDrilldownBack = (): void => {
    const next = goBackDrilldown(drilldownNav)
    setDrilldownNav(next)
    ensureDirLoaded(next.currentDir)
  }

  const handleDrilldownForward = (): void => {
    const next = goForwardDrilldown(drilldownNav)
    setDrilldownNav(next)
    ensureDirLoaded(next.currentDir)
  }

  const handleBrowseModeChange = (nextMode: FileBrowseMode): void => {
    setBrowseMode(nextMode)
    saveFileBrowseMode(nextMode)
    if (nextMode !== 'drilldown') return
    if (drilldownNav.currentDir) {
      ensureDirLoaded(drilldownNav.currentDir)
      return
    }
    const parent = parentDirOf(selectedPath)
    if (parent) {
      setDrilldownNav(createDrilldownNav(parent))
      ensureDirLoaded(parent)
    }
  }

  const handleCopy = (text: string, label: string): void => {
    if (!navigator.clipboard?.writeText) {
      toast.error(new Error('当前环境不支持剪贴板写入'), `复制${label}失败`)
      return
    }
    void navigator.clipboard
      .writeText(text)
      .then(() => toast.success(`已复制${label}`))
      .catch(err => toast.error(err, `复制${label}失败`))
  }

  const handleTabKeyDown = (event: React.KeyboardEvent<HTMLDivElement>): void => {
    if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 's') return
    if (!editor.editable && !editor.isDirty) return
    event.preventDefault()
    if (editor.isDirty) editor.handleSave()
  }

  const rootEntries = rootTree.data?.entries ?? []
  const rootHiddenCount = rootTree.data?.hiddenIgnoredCount ?? 0
  const flatNodes = React.useMemo(
    () => flattenTree(rootEntries, expanded, subDirs),
    [expanded, rootEntries, subDirs],
  )
  const sourceKind = rootTree.data?.source ?? active.source
  const snapshotCommit = rootTree.data?.commit

  const sidebarControls = (
    <FilesSidebarControls
      status={status}
      options={options}
      active={active}
      sourceKind={sourceKind}
      snapshotCommit={snapshotCommit}
      includeIgnored={includeIgnored}
      rootHiddenCount={rootHiddenCount}
      selectedPath={selectedPath}
      onSelectView={handleSelectView}
      onToggleIgnored={handleToggleIgnored}
      onRefresh={handleRefresh}
      onCopy={handleCopy}
    />
  )

  return (
    <SpaceWorkspaceLayout sidebarHeader={sidebarHeader} sidebarExtra={sidebarControls} banners={banners}>
      <div className="cc-files-tab" tabIndex={-1} onKeyDown={handleTabKeyDown}>
        {!active.viewable ? (
          <div className="cc-files-unavailable">
            <EmptyState
              title="当前目标不可查看文件"
              detail={active.disabledReason ?? '请切换到空间根目录或其他可查看的分支。'}
            />
          </div>
        ) : (
          <div className="cc-files-split">
            <aside className="cc-files-split__side">
              <FilesSideBrowser
                browseMode={browseMode}
                onBrowseModeChange={handleBrowseModeChange}
                flatNodes={flatNodes}
                rootEntries={rootEntries}
                rootLoading={rootTree.loading}
                rootError={rootTree.error}
                subDirs={subDirs}
                drilldownNav={drilldownNav}
                drilldownRootLabel={
                  active.scope === 'space'
                    ? spaceRootLabel(status?.kind)
                    : active.repoName
                      ? `${active.repoName} · ${active.target}`
                      : active.target
                }
                selectedPath={selectedPath}
                includeIgnored={includeIgnored}
                onRetryRoot={rootTree.refresh}
                onRetryDir={dirPath =>
                  fetchDir(dirPath, active.scope, active.repo, active.target, includeIgnored, genRef.current)
                }
                onSelectTreeEntry={handleSelectEntry}
                onSelectFile={handleSelectFile}
                onDrilldownNavigate={handleDrilldownNavigate}
                onDrilldownBack={handleDrilldownBack}
                onDrilldownForward={handleDrilldownForward}
              />
            </aside>
            <section className="cc-files-split__main">
              <FilePreviewPane
                selectedPath={selectedPath}
                preview={preview.data}
                loading={preview.loading}
                error={preview.error}
                editable={editor.editable}
                editorText={editor.editorText}
                isDirty={editor.isDirty}
                diskChanged={editor.diskChanged}
                saving={editor.saving}
                onRetry={preview.refresh}
                onCopy={handleCopy}
                onDraftChange={editor.handleDraftChange}
                onSave={editor.handleSave}
                onDiscard={editor.handleDiscard}
              />
            </section>
          </div>
        )}

        {editor.conflict ? (
          <FileConflictDialog
            path={editor.conflict.path}
            myContent={editor.conflict.myContent}
            conflict={editor.conflict.conflict}
            resolving={editor.saving}
            onUseDisk={editor.handleUseDisk}
            onKeepMine={editor.handleKeepMine}
            onCancel={editor.handleCancelConflict}
          />
        ) : null}
      </div>
    </SpaceWorkspaceLayout>
  )
}

function FilesSideBrowser(props: {
  browseMode: FileBrowseMode
  onBrowseModeChange: (mode: FileBrowseMode) => void
  flatNodes: ReturnType<typeof flattenTree>
  rootEntries: FileEntry[]
  rootLoading: boolean
  rootError: import('../../backend/errors.ts').BackendError | undefined
  subDirs: ReadonlyMap<string, DirectoryState>
  drilldownNav: DrilldownNavState
  drilldownRootLabel: string
  selectedPath: string
  includeIgnored: boolean
  onRetryRoot: () => void
  onRetryDir: (dirPath: string) => void
  onSelectTreeEntry: (entry: FileEntry) => void
  onSelectFile: (entry: FileEntry) => void
  onDrilldownNavigate: (dirPath: string) => void
  onDrilldownBack: () => void
  onDrilldownForward: () => void
}): JSX.Element {
  const {
    browseMode,
    onBrowseModeChange,
    flatNodes,
    rootEntries,
    rootLoading,
    rootError,
    subDirs,
    drilldownNav,
    drilldownRootLabel,
    selectedPath,
    includeIgnored,
    onRetryRoot,
    onRetryDir,
    onSelectTreeEntry,
    onSelectFile,
    onDrilldownNavigate,
    onDrilldownBack,
    onDrilldownForward,
  } = props

  const currentDir = drilldownNav.currentDir
  const activeSub = currentDir ? subDirs.get(currentDir) : undefined
  const drilldownEntries = currentDir ? (activeSub?.entries ?? []) : rootEntries
  const drilldownLoading = currentDir ? (!activeSub || activeSub.loading) : rootLoading

  return (
    <>
      <div className="cc-files-pane-head">
        <span className="cc-files-pane-head__title">{browseMode === 'drilldown' ? '层级浏览' : '目录树'}</span>
        <Segmented
          ariaLabel="文件浏览方式"
          options={BROWSE_MODE_OPTIONS}
          value={browseMode}
          onChange={value => onBrowseModeChange(value as FileBrowseMode)}
        />
      </div>
      {browseMode === 'drilldown' ? (
        <FileDrilldownPane
          nav={drilldownNav}
          rootLabel={drilldownRootLabel}
          entries={drilldownEntries}
          loading={drilldownLoading}
          errorMessage={currentDir ? activeSub?.error : undefined}
          rootError={currentDir ? undefined : rootError}
          selectedPath={selectedPath}
          includeIgnored={includeIgnored}
          onNavigateDir={onDrilldownNavigate}
          onBack={onDrilldownBack}
          onForward={onDrilldownForward}
          onRetry={() => (currentDir ? onRetryDir(currentDir) : onRetryRoot())}
          onSelectFile={onSelectFile}
        />
      ) : (
        <FileTreePane
          nodes={flatNodes}
          loading={rootLoading}
          error={rootError}
          selectedPath={selectedPath}
          includeIgnored={includeIgnored}
          onRetryRoot={onRetryRoot}
          onSelectEntry={onSelectTreeEntry}
          onRetryDir={onRetryDir}
        />
      )}
    </>
  )
}

type FilesSidebarControlsProps = {
  status: Status | undefined
  options: ReturnType<typeof buildViewOptions>
  active: ReturnType<typeof resolveActiveOption>
  sourceKind: 'disk' | 'git'
  snapshotCommit: string | undefined
  includeIgnored: boolean
  rootHiddenCount: number
  selectedPath: string
  onSelectView: (value: string) => void
  onToggleIgnored: (checked: boolean) => void
  onRefresh: () => void
  onCopy: (text: string, label: string) => void
}

function FilesSidebarControls(props: FilesSidebarControlsProps): JSX.Element {
  const {
    status,
    options,
    active,
    sourceKind,
    snapshotCommit,
    includeIgnored,
    rootHiddenCount,
    selectedPath,
    onSelectView,
    onToggleIgnored,
    onRefresh,
    onCopy,
  } = props
  const crumbs = breadcrumbSegments(selectedPath)
  const rootLabel = spaceRootLabel(status?.kind)
  const isPlainFolder = status?.kind === 'folder' && options.length <= 1
  const multiRepo = (status?.repos.length ?? 0) > 1
  const sourceLabel =
    sourceKind === 'disk' ? '磁盘实时' : `Git 快照${snapshotCommit ? ` · ${shortCommit(snapshotCommit)}` : ''}`
  const groupedRepos = React.useMemo(() => {
    if (!multiRepo) return []
    const groups: { repo: string; label: string; items: typeof options }[] = []
    const byRepo = new Map<string, { repo: string; label: string; items: typeof options }>()
    for (const option of options) {
      if (option.scope !== 'target') continue
      let group = byRepo.get(option.repo)
      if (!group) {
        group = { repo: option.repo, label: option.repoName ?? option.repo, items: [] }
        byRepo.set(option.repo, group)
        groups.push(group)
      }
      group.items.push(option)
    }
    return groups
  }, [multiRepo, options])
  const crumbRootLabel =
    active.scope === 'space' ? rootLabel : active.repoName ? `${active.repoName} · ${active.target}` : active.target

  return (
    <div className="cc-files-bar">
      {isPlainFolder ? (
        <span className="cc-files-bar__root-tag">{rootLabel}</span>
      ) : (
        <label className="cc-files-bar__picker">
          <span className="cc-files-bar__label">视图</span>
          <select value={active.value} onChange={event => onSelectView(event.target.value)}>
            {multiRepo ? (
              <>
                {options
                  .filter(option => option.scope === 'space')
                  .map(option => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                {groupedRepos.map(group => (
                  <optgroup key={group.repo} label={group.label}>
                    {group.items.map(option => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </optgroup>
                ))}
              </>
            ) : (
              options.map(option => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))
            )}
          </select>
        </label>
      )}

      <div className="cc-files-bar__status-row">
        <Badge tone={sourceKind === 'disk' ? 'ok' : 'neutral'}>{sourceLabel}</Badge>
        <Button variant="secondary" className="cc-files-bar__refresh" onClick={onRefresh} disabled={!active.viewable}>
          刷新
        </Button>
      </div>

      <div className="cc-files-toggle-card">
        <Switch
          checked={includeIgnored}
          onChange={onToggleIgnored}
          label="显示忽略目录"
          hint={!includeIgnored && rootHiddenCount > 0 ? `已隐藏 ${rootHiddenCount} 项` : undefined}
        />
      </div>

      <div className="cc-files-crumb" aria-label="当前路径">
        <div className="cc-files-crumb__head">
          <span className="cc-files-crumb__root">{crumbRootLabel}</span>
          {selectedPath ? (
            <button
              type="button"
              className="cc-files-tree__link cc-files-crumb__copy"
              onClick={() => onCopy(selectedPath, '路径')}
            >
              复制路径
            </button>
          ) : null}
        </div>
        {crumbs.length > 0 ? (
          <div className="cc-files-crumb__trail">
            {crumbs.map((seg, idx) => (
              <React.Fragment key={seg.path}>
                {idx > 0 ? (
                  <span className="cc-files-crumb__sep" aria-hidden="true">
                    /
                  </span>
                ) : null}
                <span className={seg.isLast ? 'cc-files-crumb__current' : 'cc-files-crumb__part'}>{seg.label}</span>
              </React.Fragment>
            ))}
          </div>
        ) : (
          <div className="cc-files-crumb__hint">
            <Mono>{status?.root ?? ''}</Mono>
          </div>
        )}
      </div>
    </div>
  )
}
