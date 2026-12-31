import {
  getFiletypeFromFileName,
  type DiffsHighlighter,
  type SupportedLanguages,
  type ThemedToken,
} from '@pierre/diffs'

export type HighlightThemeName = 'pierre-light' | 'pierre-dark'

export type HighlightToken = {
  content: string
  color?: string
}

export type HighlightedLine = readonly HighlightToken[]

/** 超大单文件实时着色保护阈值：超过 300K 字符自动退回纯文本，避免输入期主线程卡顿。 */
export const MAX_HIGHLIGHT_CHARS = 300_000

const INI_LIKE_DOTFILES = new Set([
  '.gitignore',
  '.dockerignore',
  '.npmignore',
  '.gitattributes',
  '.editorconfig',
  '.prettierignore',
  '.eslintignore',
])

const JSONC_FILENAMES = new Set(['tsconfig.json', 'jsconfig.json'])

function extractBaseName(filePath: string): string {
  const normalized = filePath.replace(/\\/g, '/').replace(/\/+$/, '')
  const slash = normalized.lastIndexOf('/')
  return slash >= 0 ? normalized.slice(slash + 1) : normalized
}

export function resolveHighlightTheme(themeMode: 'light' | 'dark'): HighlightThemeName {
  return themeMode === 'dark' ? 'pierre-dark' : 'pierre-light'
}

/**
 * 将相对路径或文件名映射为 Shiki 支持的语言标识：
 * 优先补齐 .env*、忽略清单与 tsconfig 等常见工程配置，其余复用 @pierre/diffs 内置全量后缀表。
 */
export function resolveHighlightLanguage(filePath: string): SupportedLanguages {
  const baseName = extractBaseName(filePath)
  if (!baseName) return 'text'
  const lower = baseName.toLowerCase()

  if (lower === '.env' || lower.startsWith('.env.') || lower.endsWith('.env')) {
    return 'dotenv'
  }
  if (INI_LIKE_DOTFILES.has(lower)) {
    return 'ini'
  }
  if (JSONC_FILENAMES.has(lower)) {
    return 'jsonc'
  }
  return getFiletypeFromFileName(baseName)
}

export function shouldHighlightCode(code: string, lang: SupportedLanguages): boolean {
  return lang !== 'text' && code.length > 0 && code.length <= MAX_HIGHLIGHT_CHARS
}

function normalizeLineTokens(line: readonly ThemedToken[]): HighlightedLine {
  if (line.length === 0) return []
  return line.map(token => (token.color ? { content: token.content, color: token.color } : { content: token.content }))
}

/**
 * 调用已就绪的共享 Shiki 高亮器执行逐行分词，并严格保证输出行数与原文本 split('\n') 1:1 对齐：
 * 仅保留前景色（不改变字重/斜体），确保透明编辑层光标与彩色镜像层像素级重合。
 */
export function tokenizeCodeLines(
  highlighter: DiffsHighlighter,
  code: string,
  lang: SupportedLanguages,
  theme: HighlightThemeName,
): HighlightedLine[] {
  const normalized = code.replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  const expectedLines = normalized.split('\n')
  const { tokens } = highlighter.codeToTokens(normalized, { lang, theme })

  const result: HighlightedLine[] = new Array<HighlightedLine>(expectedLines.length)
  for (let i = 0; i < expectedLines.length; i += 1) {
    const rawLine = tokens[i]
    if (rawLine) {
      result[i] = normalizeLineTokens(rawLine)
    } else {
      const fallback = expectedLines[i]
      result[i] = fallback ? [{ content: fallback }] : []
    }
  }
  return result
}
