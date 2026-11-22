import * as React from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import type { Guide, GuideList } from '../api/types.ts'
import { useCall } from '../backend/BackendProvider.tsx'
import type { BackendError } from '../backend/errors.ts'
import { toBackendError } from '../backend/errors.ts'
import { ErrorBanner } from '../ui/ErrorBanner.tsx'
import { Loading } from '../ui/Loading.tsx'

/** GuidesPage 是内嵌指南：左栏目录，右侧渲染 Markdown。 */
export function GuidesPage(): JSX.Element {
  const call = useCall()
  const [list, setList] = React.useState<GuideList | undefined>(undefined)
  const [listError, setListError] = React.useState<BackendError | undefined>(undefined)
  const [selected, setSelected] = React.useState('')
  const [guide, setGuide] = React.useState<Guide | undefined>(undefined)
  const [guideError, setGuideError] = React.useState<BackendError | undefined>(undefined)
  const [loadingGuide, setLoadingGuide] = React.useState(false)
  // 每次重试自增，触发正文重新请求。
  const [attempt, setAttempt] = React.useState(0)

  // 目录只请求一次。
  const loadList = React.useCallback(async () => {
    setListError(undefined)
    try {
      const result = await call('guides.list', {})
      setList(result)
      setSelected(current => current || result.guides[0]?.name || '')
    } catch (error) {
      setListError(toBackendError(error))
    }
  }, [call])

  React.useEffect(() => {
    void loadList()
  }, [loadList])

  // 切换指南时请求正文，不轮询。
  React.useEffect(() => {
    if (!selected) return
    let cancelled = false
    setLoadingGuide(true)
    setGuideError(undefined)
    void (async () => {
      try {
        const result = await call('guides.get', { name: selected })
        if (!cancelled) setGuide(result)
      } catch (error) {
        if (!cancelled) setGuideError(toBackendError(error))
      } finally {
        if (!cancelled) setLoadingGuide(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [attempt, call, selected])

  const guides = list?.guides ?? []

  return (
    <section className="cc-page cc-page--guides">
      <aside className="cc-guides__list">
        <h1 className="cc-page__title">指南</h1>
        {listError ? <ErrorBanner error={listError} onRetry={() => void loadList()} /> : null}
        {list === undefined && !listError ? (
          <Loading />
        ) : (
          <nav className="cc-guides__nav">
            {guides.map(item => (
              <button
                key={item.name}
                type="button"
                className={`cc-guides__item${item.name === selected ? ' cc-guides__item--active' : ''}`}
                aria-current={item.name === selected ? 'page' : undefined}
                onClick={() => setSelected(item.name)}
              >
                <span className="cc-guides__item-title">{item.title}</span>
                <span className="cc-guides__item-summary">{item.summary}</span>
                <span className="cc-guides__item-when">何时读：{item.when}</span>
              </button>
            ))}
          </nav>
        )}
      </aside>

      <div className="cc-guides__body">
        {guideError ? (
          <ErrorBanner error={guideError} onRetry={() => setAttempt(current => current + 1)} />
        ) : null}
        {loadingGuide ? (
          <Loading />
        ) : guide ? (
          <article className="cc-markdown">
            <Markdown remarkPlugins={[remarkGfm]}>{guide.content}</Markdown>
          </article>
        ) : null}
      </div>
    </section>
  )
}
