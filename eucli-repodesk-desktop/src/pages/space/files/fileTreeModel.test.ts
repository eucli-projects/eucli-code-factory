import assert from 'node:assert/strict'
import test from 'node:test'
import type { FileEntry, Status } from '../../../api/types.ts'
import {
  branchFilesViewable,
  breadcrumbSegments,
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
  assert.equal(encodeViewChoice('space', ''), 'space')
  assert.deepEqual(decodeViewChoice('space'), { scope: 'space', target: '' })
  assert.equal(encodeViewChoice('target', 'feat/demo'), 'target:feat/demo')
  assert.deepEqual(decodeViewChoice('target:feat/demo'), { scope: 'target', target: 'feat/demo' })
})

void test('buildViewOptions 区分 dev-space 与 repo，并标注磁盘实时/Git 快照与不可查看原因', () => {
  const status: Status = {
    id: 'sp1',
    root: 'E:/demo-dev-space',
    kind: 'dev-space',
    repoRoot: 'E:/demo-dev-space/demo',
    mainBranch: 'main',
    branches: [
      { name: 'main', main: true, checkedOut: true, worktree: 'E:/demo-dev-space/demo', head: 'aaaa' },
      { name: 'release/v1', main: false, checkedOut: false, head: 'bbbb' },
      { name: 'empty-ref', main: false, checkedOut: false },
      { name: 'broken', main: false, checkedOut: true, worktree: 'E:/missing', problem: '工作树不存在' },
    ],
    problems: [],
  }
  const options = buildViewOptions(status)
  assert.equal(options.length, 5)
  assert.equal(options[0].scope, 'space')
  assert.match(options[0].label, /空间根目录/)
  assert.equal(options[1].source, 'disk')
  assert.equal(options[1].viewable, true)
  assert.equal(options[2].source, 'git')
  assert.equal(options[2].viewable, true)
  assert.equal(options[3].viewable, false)
  assert.match(options[3].disabledReason ?? '', /尚无提交/)
  assert.equal(options[4].viewable, false)
  assert.equal(options[4].disabledReason, '工作树不存在')

  // 不存在的目标回退至空间根目录。
  const fallback = resolveActiveOption(options, { scope: 'target', target: 'gone' })
  assert.equal(fallback.scope, 'space')

  // 普通非 Git 文件夹仅提供文件夹根目录选项。
  const folderOptions = buildViewOptions({
    id: 'sp-folder',
    root: 'E:/notes',
    kind: 'folder',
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

void test('flattenTree 按层级展开子目录、折叠计数、加载态与错误态', () => {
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

  const nodes = flattenTree(rootEntries, 2, expanded, subDirs, false)
  assert.deepEqual(
    nodes.map(n => `${n.kind}:${n.depth}:${n.kind === 'entry' ? n.entry.path : n.kind === 'folded' ? n.count : ''}`),
    ['entry:0:src', 'entry:1:src/index.ts', 'folded:1:1', 'entry:0:README.md', 'folded:0:2'],
  )

  // includeIgnored=true 时不产生 folded 提示节点。
  const fullNodes = flattenTree(rootEntries, 2, expanded, subDirs, true)
  assert.equal(
    fullNodes.some(n => n.kind === 'folded'),
    false,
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
