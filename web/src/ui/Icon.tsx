import type { ReactNode } from 'react'

export type IconName =
  | 'check'
  | 'x'
  | 'clock'
  | 'slash'
  | 'arrow-left'
  | 'arrow-up'
  | 'arrow-down'
  | 'copy'
  | 'download'
  | 'external'
  | 'sun'
  | 'moon'
  | 'search'
  | 'cpu'
  | 'memory'
  | 'disk'
  | 'alert'
  | 'flag'
  | 'branch'
  | 'commit'
  | 'skip'
  | 'arrow-right'
  | 'pr'
  | 'merge'
  | 'keyboard'

const paths: Record<IconName, ReactNode> = {
  check: <path d="M3.5 8.5l3 3 6-7" />,
  x: <path d="M4 4l8 8M12 4l-8 8" />,
  clock: (
    <>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M8 5v3.2l2 1.3" />
    </>
  ),
  slash: (
    <>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M4.2 11.8l7.6-7.6" />
    </>
  ),
  skip: <path d="M4 4l5 4-5 4zM11.5 4v8" />,
  'arrow-left': <path d="M13 8H3.5M7.5 4L3.5 8l4 4" />,
  'arrow-up': <path d="M8 13V3.5M4 7.5l4-4 4 4" />,
  'arrow-down': <path d="M8 3v9.5M4 8.5l4 4 4-4" />,
  copy: (
    <>
      <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
      <path d="M10.5 3.5v-.5a1 1 0 00-1-1h-6a1 1 0 00-1 1v6a1 1 0 001 1h.5" />
    </>
  ),
  download: <path d="M8 2.5v8M4.5 7l3.5 3.5L11.5 7M3 13.5h10" />,
  external: (
    <path d="M9.5 2.5h4v4M13.5 2.5L7.5 8.5M11.5 9.5v3a1 1 0 01-1 1h-7a1 1 0 01-1-1v-7a1 1 0 011-1h3" />
  ),
  sun: (
    <>
      <circle cx="8" cy="8" r="2.75" />
      <path d="M8 1.5v1.5M8 13v1.5M1.5 8H3M13 8h1.5M3.4 3.4l1.1 1.1M11.5 11.5l1.1 1.1M3.4 12.6l1.1-1.1M11.5 4.5l1.1-1.1" />
    </>
  ),
  moon: <path d="M13 9.5A5.5 5.5 0 016.5 3a5.5 5.5 0 106.5 6.5z" />,
  search: (
    <>
      <circle cx="7" cy="7" r="4.25" />
      <path d="M10.2 10.2l3.3 3.3" />
    </>
  ),
  cpu: (
    <>
      <rect x="4" y="4" width="8" height="8" rx="1" />
      <path d="M6.5 6.5h3v3h-3zM6 2v2M10 2v2M6 12v2M10 12v2M2 6h2M2 10h2M12 6h2M12 10h2" />
    </>
  ),
  memory: <path d="M2.5 5h11v6h-11zM5 11v2M8 11v2M11 11v2M5 7.5h1M8 7.5h1M11 7.5h1" />,
  disk: (
    <>
      <ellipse cx="8" cy="4.5" rx="5" ry="2" />
      <path d="M3 4.5v7c0 1.1 2.2 2 5 2s5-.9 5-2v-7M3 8c0 1.1 2.2 2 5 2s5-.9 5-2" />
    </>
  ),
  alert: <path d="M8 2.5l6 10.5H2zM8 6.5v3M8 11.2v.3" />,
  flag: <path d="M3.5 14V2.5M3.5 3h8l-2 3 2 3h-8" />,
  branch: (
    <>
      <circle cx="4.5" cy="3.5" r="1.5" />
      <circle cx="4.5" cy="12.5" r="1.5" />
      <circle cx="11.5" cy="5.5" r="1.5" />
      <path d="M4.5 5v6M11.5 7c0 2.5-7 1.5-7 4" />
    </>
  ),
  'arrow-right': <path d="M3 8h9.5M8.5 4l4 4-4 4" />,
  pr: (
    <>
      <circle cx="4.5" cy="3.5" r="1.5" />
      <circle cx="4.5" cy="12.5" r="1.5" />
      <circle cx="11.5" cy="12.5" r="1.5" />
      <path d="M4.5 5v6M11.5 11V6.5a2 2 0 00-2-2H8M9.5 2.5L8 4.5l1.5 2" />
    </>
  ),
  merge: (
    <>
      <circle cx="4.5" cy="3.5" r="1.5" />
      <circle cx="4.5" cy="12.5" r="1.5" />
      <circle cx="11.5" cy="8" r="1.5" />
      <path d="M4.5 5v6M4.5 5c0 2 2 3 5.5 3" />
    </>
  ),
  keyboard: (
    <>
      <rect x="1.5" y="4" width="13" height="8" rx="1.5" />
      <path d="M4 6.75h.01M6.5 6.75h.01M9 6.75h.01M11.5 6.75h.01M5 9.5h6" />
    </>
  ),
  commit: (
    <>
      <circle cx="8" cy="8" r="2.5" />
      <path d="M1.5 8h4M10.5 8h4" />
    </>
  ),
}

export type IconProps = { name: IconName; size?: number; label?: string; className?: string }

export const Icon = ({ name, size = 16, label, className }: IconProps) => (
  <svg
    className={className ? `icon ${className}` : 'icon'}
    width={size}
    height={size}
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    strokeWidth={1.5}
    strokeLinecap="round"
    strokeLinejoin="round"
    role={label ? 'img' : undefined}
    aria-label={label}
    aria-hidden={label ? undefined : true}
  >
    {paths[name]}
  </svg>
)
