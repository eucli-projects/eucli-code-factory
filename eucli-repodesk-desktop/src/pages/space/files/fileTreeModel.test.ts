import assert from 'node:assert/strict'
import test from 'node:test'
import type { FileEntry, Status } from '../../../api/types.ts'
import {
  branchFilesViewable,
  breadcrumbSegments,
  buildFileViewSelectSections,
  buildViewOptions,
  decodeViewChoice,
  encodeViewChoice,
  flattenTree,
  formatBytes,
  resolveActiveOption,
  splitTextLines,
} from './fileTreeModel.ts'
import type { DirectoryState } from './fileTreeModel.ts'

void test('encodeViewChoice 与 decodeViewChoice 往返一致', () => {
  assert.equal(encodeViewChoice('space', '', ''), 'space')
  assert.deepEqual(decodeViewChoice('space'), { scope: 'space', repo: '', target: '' })
  assert.equal(encodeViewChoice('target', 'app', 'feat/demo'), 'target:app\u0000feat/demo')
  assert.deepEqual(decodeViewChoice('target:app\u0000feat/demo'), {
    scope: 'target',
    repo: 'app',
    target: 'feat/demo',
  })
  assert.deepEqual(decodeViewChoice('target:feat/demo'), { scope: 'target', repo: '', target: 'feat/demo' })
})

void test('buildViewOptions 支持多仓库目录、单仓库与普通文件夹，并标注磁盘实时/Git 快照与不可查看原因', () => {
  const appBranches = [
    { name: 'main', main: true, checkedOut: true, worktree: 'E:/ws/app', head: 'aaaa' },
    { name: 'release/v1', main: false, checkedOut: false, head: 'bbbb' },
    { name: 'empty-ref', main: false, checkedOut: false },
    { name: 'broken', main: false, checkedOut: true, worktree: 'E:/missing', problem: '工作树不存在' },
  ]
  const mgmtBranches = [
    { name: 'main', main: true, checkedOut: true, worktree: 'E:/ws/management', head: 'cccc' },
  ]
  const status: Status = {
    id: 'sp1',
    root: 'E:/ws',
    kind: 'multi-repo',
    repos: [
      { id: 'app', name: 'app', root: 'E:/ws/app', mainBranch: 'main', branches: appBranches, problems: [] },
      { id: 'management', name: 'management', root: 'E:/ws/management', mainBranch: 'main', branches: mgmtBranches, problems: [] },
    ],
    repoRoot: 'E:/ws/app',
    mainBranch: 'main',
    branches: appBranches,
    problems: [],
  }
  const options = buildViewOptions(status)
  assert.equal(options.length, 6)
  assert.equal(options[0].scope, 'space')
  assert.match(options[0].label, /目录根目录/)
  assert.equal(options[1].repo, 'app')
  assert.equal(options[1].repoName, 'app')
  assert.equal(options[1].source, 'disk')
  assert.equal(options[1].viewable, true)
  assert.equal(options[2].source, 'git')
  assert.equal(options[2].viewable, true)
  assert.equal(options[3].viewable, false)
  assert.match(options[3].disabledReason ?? '', /尚无提交/)
  assert.equal(options[4].viewable, false)
  assert.equal(options[4].disabledReason, '工作树不存在')
  assert.equal(options[5].repo, 'management')
  assert.equal(options[5].repoName, 'management')
  assert.equal(options[5].target, 'main')

  // 不存在的目标回退至目录根目录；同分支名按 repo 精确区分。
  const pickedMgmt = resolveActiveOption(options, { scope: 'target', repo: 'management', target: 'main' })
  assert.equal(pickedMgmt.repo, 'management')
  const fallback = resolveActiveOption(options, { scope: 'target', repo: 'app', target: 'gone' })
  assert.equal(fallback.scope, 'space')

  // 普通非 Git 文件夹仅提供文件夹根目录选项。
  const folderOptions = buildViewOptions({
    id: 'sp-folder',
    root: 'E:/notes',
    kind: 'folder',
    repos: [],
    repoRoot: '',
    mainBranch: '',
    branches: [],
    problems: [],
  })
  assert.equal(folderOptions.length, 1)
  assert.equal(folderOptions[0].scope, 'space')
  assert.equal(folderOptions[0].source, 'disk')
  assert.equal(folderOptions[0].viewable, true)
  assert.match(folderOptions[0].label, /文件夹根目录/)
})

void test('branchFilesViewable 允许无提交的已检出工作树，拒绝无提交的未检出分支', () => {
  assert.equal(
    branchFilesViewable({ name: 'main', main: true, checkedOut: true, worktree: '/repo' }).viewable,
    true,
  )
  assert.equal(branchFilesViewable({ name: 'orphan', main: false, checkedOut: false }).viewable, false)
})

void test('flattenTree 按层级展开子目录、加载态与空目录，不插入内联折叠忽略行', () => {
  const rootEntries: FileEntry[] = [
    { name: 'src', path: 'src', kind: 'dir', ignored: false },
    { name: 'README.md', path: 'README.md', kind: 'file', size: 12, ignored: false },
  ]
  const expanded = new Set<string>(['src'])
  const subDirs = new Map<string, DirectoryState>([
    [
      'src',
      {
        entries: [{ name: 'index.ts', path: 'src/index.ts', kind: 'file', size: 30, ignored: false }],
        hiddenIgnoredCount: 1,
        loading: false,
      },
    ],
  ])

  const nodes = flattenTree(rootEntries, expanded, subDirs)
  assert.deepEqual(
    nodes.map(n => `${n.kind}:${n.depth}:${n.kind === 'entry' ? n.entry.path : n.dirPath}`),
    ['entry:0:src', 'entry:1:src/index.ts', 'entry:0:README.md'],
  )
})

void test('breadcrumbSegments、formatBytes 与 splitTextLines 处理边界值', () => {
  assert.deepEqual(breadcrumbSegments(''), [])
  assert.deepEqual(breadcrumbSegments('src/pages/App.tsx'), [
    { label: 'src', path: 'src', isLast: false },
    { label: 'pages', path: 'src/pages', isLast: false },
    { label: 'App.tsx', path: 'src/pages/App.tsx', isLast: true },
  ])
  assert.equal(formatBytes(undefined), '—')
  assert.equal(formatBytes(0), '0 B')
  assert.equal(formatBytes(2048), '2.0 KB')
  assert.equal(formatBytes(2 * 1024 * 1024), '2.00 MB')
  assert.deepEqual(splitTextLines(''), [])
  assert.deepEqual(splitTextLines('a\r\nb\n'), ['a', 'b'])
  assert.deepEqual(splitTextLines('single'), ['single'])
})

void test('buildFileViewSelectSections 在多仓库下按子仓库分段并生成状态徽标', () => {
  const status: Status = {
    id: 'sp1',
    root: 'E:/ws',
    kind: 'multi-repo',
    repos: [
      {
        id: 'app',
        name: 'app',
        root: 'E:/ws/app',
        mainBranch: 'main',
        branches: [
          { name: 'main', main: true, checkedOut: true, worktree: 'E:/ws/app', head: 'aaaa' },
          { name: 'old', main: false, checkedOut: false, head: 'bbbb' },
        ],
        problems: [],
      },
      {
        id: 'docs',
        name: 'docs',
        root: 'E:/ws/docs',
        mainBranch: 'main',
        branches: [{ name: 'main', main: true, checkedOut: true, worktree: 'E:/ws/docs', head: 'cccc' }],
        problems: [],
      },
    ],
    repoRoot: 'E:/ws/app',
    mainBranch: 'main',
    branches: [],
    problems: [],
  }
  const sections = buildFileViewSelectSections(buildViewOptions(status), '目录根目录', true)
  assert.equal(sections.length, 3)
  assert.equal(sections[0].label, undefined)
  assert.equal(sections[0].options[0].label, '目录根目录')
  assert.equal(sections[1].label, 'app')
  assert.deepEqual(
    sections[1].options.map(item => item.label),
    ['main', 'old'],
  )
  assert.equal(sections[2].label, 'docs')
})
