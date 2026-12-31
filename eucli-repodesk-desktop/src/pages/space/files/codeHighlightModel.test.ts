import assert from 'node:assert/strict'
import test from 'node:test'
import { getSharedHighlighter } from '@pierre/diffs'
import {
  MAX_HIGHLIGHT_CHARS,
  resolveHighlightLanguage,
  resolveHighlightTheme,
  shouldHighlightCode,
  tokenizeCodeLines,
} from './codeHighlightModel.ts'

void test('resolveHighlightLanguage 覆盖主流源码、配置、Docker 与环境变量文件', () => {
  const cases: [string, string][] = [
    ['docker-compose.override.example.yml', 'yml'],
    ['docker-compose.yml', 'yml'],
    ['Dockerfile', 'dockerfile'],
    ['.env', 'dotenv'],
    ['.env.example', 'dotenv'],
    ['.env.production.local', 'dotenv'],
    ['.gitleaks.toml', 'toml'],
    ['Cargo.toml', 'toml'],
    ['.gitignore', 'ini'],
    ['.dockerignore', 'ini'],
    ['.gitattributes', 'ini'],
    ['tsconfig.json', 'jsonc'],
    ['eucli-run.json', 'json'],
    ['src/main.tsx', 'tsx'],
    ['src\\pages\\App.ts', 'typescript'],
    ['index.js', 'javascript'],
    ['cmd/main.go', 'go'],
    ['src/lib.rs', 'rust'],
    ['script.py', 'python'],
    ['README.md', 'markdown'],
    ['styles.css', 'css'],
    ['setup.ps1', 'powershell'],
    ['Makefile', 'makefile'],
    ['notes.unknownext999', 'text'],
  ]
  for (const [filePath, expected] of cases) {
    assert.equal(
      resolveHighlightLanguage(filePath),
      expected,
      `${filePath} 应解析为 ${expected}，实际 ${resolveHighlightLanguage(filePath)}`,
    )
  }
})

void test('resolveHighlightTheme 与 shouldHighlightCode 正确处理明暗主题与大文件保护上限', () => {
  assert.equal(resolveHighlightTheme('light'), 'pierre-light')
  assert.equal(resolveHighlightTheme('dark'), 'pierre-dark')

  assert.equal(shouldHighlightCode('const a = 1', 'typescript'), true)
  assert.equal(shouldHighlightCode('', 'typescript'), false)
  assert.equal(shouldHighlightCode('plain text', 'text'), false)
  assert.equal(shouldHighlightCode('x'.repeat(MAX_HIGHLIGHT_CHARS + 1), 'typescript'), false)
})

void test('tokenizeCodeLines 经真实 Shiki 引擎为 YAML 与 TypeScript 生成多色语法 token 且严格对齐行数', async () => {
  const highlighter = await getSharedHighlighter({
    themes: ['pierre-light', 'pierre-dark'],
    langs: ['yml', 'typescript', 'dotenv'],
  })

  const yamlSample = [
    '# 复制为 docker-compose.override.yml 后按需启用',
    'services:',
    '  eucli-server:',
    '    image: "nginx:latest"',
    '',
  ].join('\n')

  const yamlLines = tokenizeCodeLines(highlighter, yamlSample, 'yml', 'pierre-light')
  assert.equal(yamlLines.length, 5)
  assert.equal(yamlLines[0].map(t => t.content).join(''), '# 复制为 docker-compose.override.yml 后按需启用')
  assert.equal(yamlLines[3].map(t => t.content).join(''), '    image: "nginx:latest"')
  assert.equal(yamlLines[4].map(t => t.content).join(''), '')

  const distinctColors = new Set(yamlLines.flat().map(t => t.color).filter(Boolean))
  assert.ok(distinctColors.size >= 3, `YAML 应包含至少 3 种区分语法色，实际：${JSON.stringify([...distinctColors])}`)

  const darkTs = tokenizeCodeLines(
    highlighter,
    'export function greet(name: string): number {\n  return name.length\n}',
    'typescript',
    'pierre-dark',
  )
  assert.equal(darkTs.length, 3)
  const tsColors = new Set(darkTs.flat().map(t => t.color).filter(Boolean))
  assert.ok(tsColors.size >= 3, `TypeScript 深色主题应包含至少 3 种语法色，实际：${JSON.stringify([...tsColors])}`)

  const envLines = tokenizeCodeLines(highlighter, '# 环境变量\nAPI_PORT=9371\n', 'dotenv', 'pierre-light')
  assert.equal(envLines.length, 3)
  assert.equal(envLines[1].map(t => t.content).join(''), 'API_PORT=9371')
})
