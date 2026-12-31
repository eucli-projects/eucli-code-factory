import { type FileBrowseMode } from '../pages/space/files/fileDrilldownModel.ts'
import { DIFF_LAYOUT_OPTIONS, type DiffLayoutMode } from '../pages/space/git/diffLayoutModel.ts'
import { Button } from '../ui/Button.tsx'
import { useConfirm } from '../ui/Confirm.tsx'
import { Segmented } from '../ui/Segmented.tsx'
import { Switch } from '../ui/Switch.tsx'
import {
  type BrowsePreferencesModel,
  type GitViewMode,
  type GlobalSpaceDefaults,
  countRememberedSpaces,
  countSpacesWithOverrides,
} from './model.ts'

export type BrowsePreferencesSettingsProps = {
  preferences: BrowsePreferencesModel
  busy?: boolean
  onUpdateDefaults: (patch: Partial<GlobalSpaceDefaults>, toastMessage?: string) => Promise<void> | void
  onResetAllOverrides: () => Promise<void> | void
  onClearAllMemories: () => Promise<void> | void
}

const BROWSE_MODE_OPTIONS: { value: FileBrowseMode; label: string }[] = [
  { value: 'tree', label: '树状展开' },
  { value: 'drilldown', label: '层级下钻' },
]

const GIT_MODE_OPTIONS: { value: GitViewMode; label: string }[] = [
  { value: 'changes', label: '未提交改动' },
  { value: 'history', label: '提交历史' },
]

/** BrowsePreferencesSettings 承载设置页中的「浏览偏好」分页：管理全局默认配置与单仓库独立记忆。 */
export function BrowsePreferencesSettings(props: BrowsePreferencesSettingsProps): JSX.Element {
  const { preferences, busy = false, onUpdateDefaults, onResetAllOverrides, onClearAllMemories } = props
  const confirm = useConfirm()
  const overrideCount = countSpacesWithOverrides(preferences)
  const rememberedCount = countRememberedSpaces(preferences)

  const handleResetOverrides = (): void => {
    if (overrideCount === 0) return
    void confirm({
      title: '恢复全部仓库跟随全局默认？',
      message: `将清除当前 ${overrideCount} 个仓库独立设置的忽略目录开关、文件浏览方式、自动折行、Diff 布局与 Git 视图模式，并保留各仓库上次打开的目录位置。`,
      confirmLabel: '全部恢复默认',
    }).then(ok => {
      if (ok) void onResetAllOverrides()
    })
  }

  const handleClearMemories = (): void => {
    if (rememberedCount === 0) return
    void confirm({
      title: '清空全部单仓库记忆？',
      message: `将清空 ${rememberedCount} 个仓库独立记忆的全部偏好与浏览位置（包括目录路径、视图选择与子仓库），全局默认设置不受影响。`,
      confirmLabel: '清空记忆',
      danger: true,
    }).then(ok => {
      if (ok) void onClearAllMemories()
    })
  }

  return (
    <div className="cc-settings-stack">
      <GlobalDefaultsPanel
        defaults={preferences.defaults}
        busy={busy}
        onUpdateDefaults={onUpdateDefaults}
      />
      <SpaceMemorySummaryPanel
        overrideCount={overrideCount}
        rememberedCount={rememberedCount}
        busy={busy}
        onResetOverrides={handleResetOverrides}
        onClearMemories={handleClearMemories}
      />
    </div>
  )
}

function GlobalDefaultsPanel(props: {
  defaults: GlobalSpaceDefaults
  busy: boolean
  onUpdateDefaults: (patch: Partial<GlobalSpaceDefaults>, toastMessage?: string) => Promise<void> | void
}): JSX.Element {
  const { defaults, busy, onUpdateDefaults } = props
  return (
    <article className="cc-panel">
      <h2 className="cc-panel__title">全局默认浏览设置</h2>
      <p className="cc-muted">
        新登记或尚未单独调整过的仓库都会自动遵循这里的默认设置；已单独修改过的仓库会保留各自记忆，不会被全局改动覆盖。
      </p>
      <div className="cc-prefs-list">
        <div className="cc-prefs-row">
          <div className="cc-prefs-row__meta">
            <span className="cc-prefs-row__title">默认显示忽略目录</span>
            <span className="cc-prefs-row__desc">
              开启后，未单独设置的仓库默认展示 .git、node_modules、构建产物等被忽略或隐藏目录。
            </span>
          </div>
          <div className="cc-prefs-row__control">
            <Switch
              checked={defaults.includeIgnored}
              disabled={busy}
              label={defaults.includeIgnored ? '默认开启' : '默认关闭'}
              onChange={checked =>
                void onUpdateDefaults(
                  { includeIgnored: checked },
                  checked ? '全局默认已设为显示忽略目录' : '全局默认已设为隐藏忽略目录',
                )
              }
            />
          </div>
        </div>

        <div className="cc-prefs-row">
          <div className="cc-prefs-row__meta">
            <span className="cc-prefs-row__title">默认文件浏览模式</span>
            <span className="cc-prefs-row__desc">
              决定进入仓库文件页时的默认展示形式：树状展开收起，或带面包屑的层级下钻。
            </span>
          </div>
          <div className="cc-prefs-row__control">
            <Segmented
              ariaLabel="全局默认文件浏览模式"
              options={BROWSE_MODE_OPTIONS}
              value={defaults.browseMode}
              onChange={value => {
                const mode = value as FileBrowseMode
                void onUpdateDefaults(
                  { browseMode: mode },
                  mode === 'drilldown' ? '全局默认文件模式已设为层级下钻' : '全局默认文件模式已设为树状展开',
                )
              }}
            />
          </div>
        </div>

        <div className="cc-prefs-row">
          <div className="cc-prefs-row__meta">
            <span className="cc-prefs-row__title">默认 Git 查看内容</span>
            <span className="cc-prefs-row__desc">
              进入带工作树的 Git 仓库视图时，默认停留在未提交改动还是提交历史。
            </span>
          </div>
          <div className="cc-prefs-row__control">
            <Segmented
              ariaLabel="全局默认 Git 查看内容"
              options={GIT_MODE_OPTIONS}
              value={defaults.gitMode}
              onChange={value => {
                const mode = value as GitViewMode
                void onUpdateDefaults(
                  { gitMode: mode },
                  mode === 'history' ? '全局默认 Git 视图已设为提交历史' : '全局默认 Git 视图已设为未提交改动',
                )
              }}
            />
          </div>
        </div>

        <div className="cc-prefs-row">
          <div className="cc-prefs-row__meta">
            <span className="cc-prefs-row__title">默认 Diff 对比布局</span>
            <span className="cc-prefs-row__desc">
              查看 Git 改动时的默认对比排布：行内统一将删增混排在一块，也支持上下分栏或左右分栏。
            </span>
          </div>
          <div className="cc-prefs-row__control">
            <Segmented
              ariaLabel="全局默认 Diff 对比布局"
              options={DIFF_LAYOUT_OPTIONS}
              value={defaults.diffLayout}
              onChange={value => {
                const layout = value as DiffLayoutMode
                const label =
                  layout === 'stacked' ? '上下分栏' : layout === 'split' ? '左右分栏' : '行内统一'
                void onUpdateDefaults({ diffLayout: layout }, `全局默认 Diff 布局已设为${label}`)
              }}
            />
          </div>
        </div>

        <div className="cc-prefs-row">
          <div className="cc-prefs-row__meta">
            <span className="cc-prefs-row__title">默认自动折行</span>
            <span className="cc-prefs-row__desc">
              开启后，代码浏览、文本编辑与 Diff 均按视口宽度软折行，保持原始行号不变。
            </span>
          </div>
          <div className="cc-prefs-row__control">
            <Switch
              checked={defaults.wordWrap}
              disabled={busy}
              label={defaults.wordWrap ? '默认折行' : '默认不折行'}
              onChange={checked =>
                void onUpdateDefaults(
                  { wordWrap: checked },
                  checked ? '全局默认已开启自动折行' : '全局默认已关闭自动折行',
                )
              }
            />
          </div>
        </div>
      </div>
    </article>
  )
}

function SpaceMemorySummaryPanel(props: {
  overrideCount: number
  rememberedCount: number
  busy: boolean
  onResetOverrides: () => void
  onClearMemories: () => void
}): JSX.Element {
  const { overrideCount, rememberedCount, busy, onResetOverrides, onClearMemories } = props
  return (
    <article className="cc-panel">
      <h2 className="cc-panel__title">单仓库独立记忆</h2>
      <p className="cc-muted">
        在任意仓库内切换忽略目录开关、树状/层级模式、下钻目录位置、文件视图分支、多仓库子仓库或 Git 模式时，都会按仓库独立持久化到数据目录的 preferences.json 中。
      </p>
      <dl className="cc-panel__facts">
        <dt>已独立自定义偏好</dt>
        <dd>{overrideCount} 个仓库</dd>
        <dt>已保存浏览上下文</dt>
        <dd>{rememberedCount} 个仓库</dd>
      </dl>
      <div className="cc-form__actions">
        <Button onClick={onResetOverrides} disabled={busy || overrideCount === 0}>
          全部恢复跟随全局默认
        </Button>
        <Button variant="danger" onClick={onClearMemories} disabled={busy || rememberedCount === 0}>
          清空全部仓库记忆
        </Button>
      </div>
    </article>
  )
}
