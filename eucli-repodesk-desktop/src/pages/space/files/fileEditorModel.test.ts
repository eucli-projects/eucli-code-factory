import assert from 'node:assert/strict'
import test from 'node:test'
import type { FilePreview } from '../../../api/types.ts'
import {
  buildEditFileKey,
  buildSaveParams,
  detectIndent,
  detectLineEnding,
  hasExternalDiskChange,
  insertIndentAtSelection,
  isGitInternalPath,
  isPreviewEditable,
  isSessionDirty,
  normalizeToLf,
  restoreLineEnding,
  updateEditSession,
} from './fileEditorModel.ts'

function diskTextPreview(overrides: Partial<FilePreview> = {}): FilePreview {
  return {
    scope: 'target',
    target: 'main',
    source: 'disk',
    path: 'notes/demo.md',
    entryKind: 'file',
    size: 12,
    contentHash: 'a'.repeat(64),
    content: { kind: 'text', text: 'line1\nline2\n', size: 12 },
    ...overrides,
  }
}

void test('isPreviewEditable 仅放行磁盘实时常规文本文件并拦截 Git 快照与 .git 内部路径', () => {
  assert.equal(isPreviewEditable(diskTextPreview()), true)
  assert.equal(
    isPreviewEditable(diskTextPreview({ size: 0, content: { kind: 'text', text: '', size: 0 } })),
    true,
  )
  assert.equal(isPreviewEditable(diskTextPreview({ source: 'git', commit: '1234567' })), false)
  assert.equal(isPreviewEditable(diskTextPreview({ path: '.git/HEAD' })), false)
  assert.equal(isPreviewEditable(diskTextPreview({ path: 'sub/.git/config' })), false)
  assert.equal(isPreviewEditable(diskTextPreview({ path: '.gitignore' })), true)
  assert.equal(isPreviewEditable(diskTextPreview({ entryKind: 'symlink', linkTarget: '../x' })), false)
  assert.equal(isPreviewEditable(diskTextPreview({ content: { kind: 'binary', size: 10 } })), false)
  assert.equal(isPreviewEditable(diskTextPreview({ content: { kind: 'tooLarge', size: 3_000_000 } })), false)
  assert.equal(isPreviewEditable(diskTextPreview({ contentHash: undefined })), false)
  assert.equal(isGitInternalPath('.github/workflows/ci.yml'), false)
})

void test('换行风格检测与还原保持 CRLF 与 LF 文件各自原样', () => {
  assert.equal(detectLineEnding('a\r\nb\r\n'), '\r\n')
  assert.equal(detectLineEnding('a\nb\n'), '\n')
  assert.equal(detectLineEnding('single-line'), '\n')
  assert.equal(normalizeToLf('a\r\nb\r\n'), 'a\nb\n')
  assert.equal(restoreLineEnding('a\nb\nc\n', '\r\n'), 'a\r\nb\r\nc\r\n')
  assert.equal(restoreLineEnding('a\nb\n', '\n'), 'a\nb\n')
})

void test('编辑会话管理草稿、改回原值自动清空以及检测外部磁盘变动', () => {
  const fileKey = buildEditFileKey('sp1', 'target:main', 'notes/demo.md')
  const preview = diskTextPreview({ content: { kind: 'text', text: 'a\r\nb\r\n', size: 6 } })

  // 1. 首次修改建立会话并记录基线与 CRLF 风格。
  const s1 = updateEditSession(null, fileKey, preview, 'a\nb-edited\n')
  assert.ok(s1)
  assert.equal(s1.eol, '\r\n')
  assert.equal(s1.baseHash, 'a'.repeat(64))
  assert.equal(isSessionDirty(s1, fileKey), true)
  assert.equal(hasExternalDiskChange(s1, fileKey, 'notes/demo.md', preview), false)

  // 2. 磁盘外部修改后 contentHash 变化，hasExternalDiskChange 立即感知但不破坏草稿。
  const newerPreview = diskTextPreview({
    contentHash: 'b'.repeat(64),
    content: { kind: 'text', text: 'external\r\n', size: 10 },
  })
  assert.equal(hasExternalDiskChange(s1, fileKey, 'notes/demo.md', newerPreview), true)

  // 3. 当外部未变动时把草稿改回基线文本，自动退出脏态。
  const reverted = updateEditSession(s1, fileKey, preview, 'a\nb\n')
  assert.equal(reverted, null)

  // 4. 构造保存载荷时自动按原 CRLF 还原正文并透传子仓库 ID。
  const params = buildSaveParams({
    space: 'sp1',
    repo: 'app',
    scope: 'target',
    target: 'main',
    path: 'notes/demo.md',
    draft: s1.draft,
    eol: s1.eol,
    expectedHash: s1.baseHash,
  })
  assert.equal(params.repo, 'app')
  assert.equal(params.content, 'a\r\nb-edited\r\n')
  assert.equal(params.expectedHash, 'a'.repeat(64))
  assert.equal(params.force, undefined)
})

void test('insertIndentAtSelection 保留文件缩进习惯并更新光标位置', () => {
  assert.equal(detectIndent('fn main() {\n  ok()\n}'), '  ')
  assert.equal(detectIndent('func main() {\n\tok()\n}'), '\t')
  assert.deepEqual(insertIndentAtSelection('hello world', 5, 5, '  '), {
    value: 'hello   world',
    cursor: 7,
  })
  assert.deepEqual(insertIndentAtSelection('abcdef', 1, 4, '\t'), {
    value: 'a\tef',
    cursor: 2,
  })
})
