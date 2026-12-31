// 零依赖轻量矢量图标，统一壳级顶栏、弹窗与缩放工具栏的视觉清晰度。

type IconProps = {
  size?: number
  className?: string
}

export function IconSettings({ size = 17, className }: IconProps): JSX.Element {
  return (
    <svg
      className={className}
      aria-hidden="true"
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.85"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <circle cx="12" cy="12" r="3.25" />
      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c0 .66.39 1.26 1 1.51.17.07.35.1.51.1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z" />
    </svg>
  )
}

export function IconSearch({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <circle cx="7" cy="7" r="4.6" stroke="currentColor" strokeWidth="1.5" />
      <path d="M10.6 10.6l3 3" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
    </svg>
  )
}

export function IconMinimize({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path d="M3 8.5h10" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
    </svg>
  )
}

export function IconMaximize({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <rect x="3.25" y="3.25" width="9.5" height="9.5" rx="1.8" stroke="currentColor" strokeWidth="1.4" />
    </svg>
  )
}

export function IconClose({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path d="M4 4l8 8M12 4l-8 8" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
    </svg>
  )
}

export function IconZoomOut({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <circle cx="7" cy="7" r="4.75" stroke="currentColor" strokeWidth="1.4" />
      <path d="M5 7h4M10.5 10.5l3 3" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
    </svg>
  )
}

export function IconZoomIn({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <circle cx="7" cy="7" r="4.75" stroke="currentColor" strokeWidth="1.4" />
      <path d="M5 7h4M7 5v4M10.5 10.5l3 3" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
    </svg>
  )
}

export function IconReset({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M3.5 8a4.5 4.5 0 1 0 1.2-3.05L3 6.5M3 3.2v3.3h3.3"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconArrowLeft({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M10.25 3.5L5.75 8l4.5 4.5"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconArrowRight({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M5.75 3.5L10.25 8l-4.5 4.5"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconChevronDown({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M4 6l4 4 4-4"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconChevronRight({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M6 4l4 4-4 4"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconFolder({ size = 15, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M2.2 4.3a1.3 1.3 0 0 1 1.3-1.3h2.8l1.3 1.4h4.9a1.3 1.3 0 0 1 1.3 1.3v6a1.3 1.3 0 0 1-1.3 1.3h-9a1.3 1.3 0 0 1-1.3-1.3V4.3Z"
        fill="currentColor"
        fillOpacity="0.16"
        stroke="currentColor"
        strokeWidth="1.3"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconFolderOpen({ size = 15, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M2.2 12.1V4.3A1.3 1.3 0 0 1 3.5 3h2.6l1.3 1.4h4.6a1.2 1.2 0 0 1 1.2 1.2v1.2"
        stroke="currentColor"
        strokeWidth="1.3"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <path
        d="M2.2 12.1 3.6 7.5a1 1 0 0 1 .96-.7h9.04a.9.9 0 0 1 .86 1.16l-1.26 4.14a1.1 1.1 0 0 1-1.05.78H3.1a.9.9 0 0 1-.9-.78Z"
        fill="currentColor"
        fillOpacity="0.14"
        stroke="currentColor"
        strokeWidth="1.3"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconFile({ size = 15, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M4 2.5h5.2L12.5 5.8v7.7a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-10a1 1 0 0 1 1-1Z"
        stroke="currentColor"
        strokeWidth="1.3"
        strokeLinejoin="round"
      />
      <path d="M9 2.5v3.5h3.5" stroke="currentColor" strokeWidth="1.3" strokeLinejoin="round" />
    </svg>
  )
}

export function IconCheck({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M3.4 8.4 6.5 11.4 12.7 4.8"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconGitBranch({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <circle cx="5" cy="3.8" r="1.75" stroke="currentColor" strokeWidth="1.4" />
      <circle cx="5" cy="12.2" r="1.75" stroke="currentColor" strokeWidth="1.4" />
      <circle cx="11.2" cy="5.2" r="1.75" stroke="currentColor" strokeWidth="1.4" />
      <path
        d="M5 5.6v4.8M11.2 7c0 2.1-1.6 3.1-4.1 3.1H5"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function IconRepo({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M3.3 3.2A1.7 1.7 0 0 1 5 1.5h7.2a.8.8 0 0 1 .8.8v10.2a.8.8 0 0 1-.8.8H5a1.7 1.7 0 0 0-1.7 1.2V3.2Z"
        stroke="currentColor"
        strokeWidth="1.35"
        strokeLinejoin="round"
      />
      <path
        d="M3.3 12.8A1.7 1.7 0 0 1 5 11.1h8"
        stroke="currentColor"
        strokeWidth="1.35"
        strokeLinecap="round"
      />
    </svg>
  )
}

export function IconLayers({ size = 14, className }: IconProps): JSX.Element {
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 16 16" width={size} height={size} fill="none">
      <path
        d="M8 2.4 2.3 5.5 8 8.6l5.7-3.1L8 2.4Z"
        stroke="currentColor"
        strokeWidth="1.35"
        strokeLinejoin="round"
      />
      <path
        d="m2.3 8.4 5.7 3.1 5.7-3.1M2.3 11.1 8 14.2l5.7-3.1"
        stroke="currentColor"
        strokeWidth="1.35"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}
