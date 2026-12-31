import * as React from 'react'
import {
  getHighlighterIfLoaded,
  getSharedHighlighter,
  type SupportedLanguages,
} from '@pierre/diffs'
import {
  resolveHighlightLanguage,
  resolveHighlightTheme,
  shouldHighlightCode,
  tokenizeCodeLines,
  type HighlightedLine,
  type HighlightThemeName,
} from './codeHighlightModel.ts'

let storeVersion = 0
const listeners = new Set<() => void>()
const inFlight = new Set<string>()
const failedKeys = new Set<string>()

function subscribeHighlightStore(listener: () => void): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

function getHighlightStoreVersion(): number {
  return storeVersion
}

function notifyHighlightListeners(): void {
  storeVersion += 1
  for (const listener of listeners) {
    listener()
  }
}

function requestGrammarLoad(lang: SupportedLanguages, theme: HighlightThemeName): void {
  const key = `${theme}:${lang}`
  if (inFlight.has(key) || failedKeys.has(key)) return
  inFlight.add(key)
  void getSharedHighlighter({ themes: [theme], langs: [lang] })
    .then(() => {
      inFlight.delete(key)
      notifyHighlightListeners()
    })
    .catch(() => {
      inFlight.delete(key)
      failedKeys.add(key)
    })
}

export type CodeHighlightResult = {
  lang: SupportedLanguages
  lines: readonly HighlightedLine[] | null
}

/**
 * useCodeHighlight 复用 @pierre/diffs 共享 Shiki 实例实时分词：
 * 通过 useSyncExternalStore 订阅语法按需装载（零 useEffect），装载前先显示纯文本，就绪后无缝切换全彩高亮。
 */
export function useCodeHighlight(
  code: string,
  filePath: string,
  themeMode: 'light' | 'dark',
): CodeHighlightResult {
  const version = React.useSyncExternalStore(subscribeHighlightStore, getHighlightStoreVersion)
  const lang = resolveHighlightLanguage(filePath)
  const theme = resolveHighlightTheme(themeMode)

  const lines = React.useMemo<readonly HighlightedLine[] | null>(() => {
    void version
    if (!shouldHighlightCode(code, lang)) return null
    const highlighter = getHighlighterIfLoaded({ theme, lang })
    if (!highlighter) {
      requestGrammarLoad(lang, theme)
      return null
    }
    try {
      return tokenizeCodeLines(highlighter, code, lang, theme)
    } catch {
      return null
    }
  }, [code, lang, theme, version])

  return { lang, lines }
}

/** 渲染单行彩色 token 序列；空行输出不换行空格以保持精确行高。 */
export function HighlightedLineText(props: {
  tokens: HighlightedLine | undefined
  fallback: string
}): JSX.Element {
  const { tokens, fallback } = props
  if (!tokens) {
    return <>{fallback === '' ? '\u00A0' : fallback}</>
  }
  if (tokens.length === 0) {
    return <>{'\u00A0'}</>
  }
  return (
    <>
      {tokens.map((token, idx) =>
        token.color ? (
          <span key={idx} style={{ color: token.color }}>
            {token.content}
          </span>
        ) : (
          <React.Fragment key={idx}>{token.content}</React.Fragment>
        ),
      )}
    </>
  )
}
