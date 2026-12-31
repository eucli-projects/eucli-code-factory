import * as React from 'react'
import { Button } from '../../../ui/Button.tsx'
import { EmptyState } from '../../../ui/EmptyState.tsx'
import { formatMediaDuration } from './mediaModel.ts'

export type VideoViewerProps = {
  src: string
  filePath: string
  onMetadata?: (meta: { width: number; height: number; duration: number } | undefined) => void
  onRetry?: () => void
}

const PLAYBACK_RATES = [0.5, 1, 1.25, 1.5, 2] as const

/**
 * VideoViewer 提供原生流式视频预览播放（支持 HTTP Range 拖拽进度、倍速与元信息展示）；
 * 严格零 useEffect、零定时器。
 */
export function VideoViewer(props: VideoViewerProps): JSX.Element {
  const { src, filePath, onMetadata, onRetry } = props
  const videoRef = React.useRef<HTMLVideoElement | null>(null)
  const [rate, setRate] = React.useState<number>(1)
  const [durationLabel, setDurationLabel] = React.useState('')
  const [loadError, setLoadError] = React.useState(false)

  const handleLoadedMetadata = (event: React.SyntheticEvent<HTMLVideoElement>) => {
    const el = event.currentTarget
    el.playbackRate = rate
    setLoadError(false)
    const duration = Number.isFinite(el.duration) ? el.duration : 0
    setDurationLabel(formatMediaDuration(duration))
    onMetadata?.({
      width: el.videoWidth || 0,
      height: el.videoHeight || 0,
      duration,
    })
  }

  const handleError = () => {
    setLoadError(true)
    onMetadata?.(undefined)
  }

  const handleRateChange = (nextRate: number) => {
    setRate(nextRate)
    if (videoRef.current) {
      videoRef.current.playbackRate = nextRate
    }
  }

  if (loadError) {
    return (
      <div className="cc-media-fallback">
        <EmptyState
          title="视频无法直接播放"
          detail={`当前内置播放器不支持 ${filePath} 的视频编码或文件无法读取；建议使用 MP4 / WebM 常见编码或重试。`}
          action={onRetry ? <Button onClick={onRetry}>重试</Button> : undefined}
        />
      </div>
    )
  }

  return (
    <div className="cc-media-viewer" data-media-viewer="video">
      <div className="cc-media-stage cc-media-stage--video" role="region" aria-label={`视频预览 ${filePath}`}>
        <video
          ref={videoRef}
          className="cc-media-video"
          src={src}
          controls
          playsInline
          preload="metadata"
          data-video-player="true"
          onLoadedMetadata={handleLoadedMetadata}
          onError={handleError}
        />
      </div>

      <div className="cc-media-toolbar" role="toolbar" aria-label="视频播放倍速">
        {durationLabel ? <span className="cc-media-toolbar__readout">{durationLabel}</span> : null}
        <span className="cc-media-toolbar__label">倍速</span>
        {PLAYBACK_RATES.map(option => (
          <button
            key={option}
            type="button"
            className={`cc-media-toolbar__pill${rate === option ? ' is-active' : ''}`}
            aria-pressed={rate === option}
            onClick={() => handleRateChange(option)}
          >
            {option}×
          </button>
        ))}
      </div>
    </div>
  )
}
