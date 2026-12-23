import type { ReactNode } from 'react'

export type IconName =
  | 'folder'
  | 'file'
  | 'file-added'
  | 'file-removed'
  | 'file-modified'
  | 'file-renamed'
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
  | 'grid'
  | 'repo'
  | 'workflow'
  | 'chart'
  | 'terminal'
  | 'sliders'
  | 'logout'
  | 'shield'
  | 'star'
  | 'menu'
  | 'chevron-right'
  | 'chevron-down'
  | 'selector'
  | 'sidebar'
  | 'book'
  | 'user'
  | 'org'
  | 'command'
  | 'info'
  | 'help'
  | 'list'
  | 'more'
  | 'expand'
  | 'link'
  | 'code'
  | 'bell'
  | 'key'
  | 'home'
  | 'logs'
  | 'trend'
  | 'refresh'
  | 'plus'
  | 'filter'
  | 'filter-off'
  | 'chevron'
  | 'x-circle'
  | 'spark'
  | 'dollar'
  | 'infinity'
  | 'stop'
  | 'browser'
  | 'flask'
  | 'play'
  | 'pause'
  | 'image'
  | 'table'
  | 'pointer'
  | 'minus'
  | 'pencil'
  | 'undo'
  | 'fit'
  | 'bolt'

const ring = (x: number, y: number, r: number): string =>
  `M${x - r} ${y}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0z`

const branches = ring(4.5, 3.5, 1.5) + ring(4.5, 12.5, 1.5)

const paths: Record<IconName, ReactNode> = {
  check: <path d="M3.5 8.5l3 3 6-7" />,
  x: <path d="M4 4l8 8M12 4l-8 8" />,
  clock: <path d={`${ring(8, 8, 5.5)}M8 5v3.2l2 1.3`} />,
  slash: <path d={`${ring(8, 8, 5.5)}M4.2 11.8l7.6-7.6`} />,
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
  branch: <path d={`${branches}${ring(11.5, 5.5, 1.5)}M4.5 5v6M11.5 7c0 2.5-7 1.5-7 4`} />,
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
  grid: <path d="M2.5 2.5h4.5v6H2.5zM9 2.5h4.5v3.5H9zM9 8h4.5v5.5H9zM2.5 10.5H7v3H2.5z" />,
  repo: (
    <path d="M4.5 2.5h8v8h-8A1.5 1.5 0 003 12V4a1.5 1.5 0 011.5-1.5zM3 12a1.5 1.5 0 001.5 1.5h8v-3M6 5.5h4" />
  ),
  workflow: <path d="M2.5 3h4v3.5h-4zM9.5 9.5h4V13h-4zM6.5 4.75H8a1.5 1.5 0 011.5 1.5v3.25" />,
  chart: <path d="M3 13.5V8.5M8 13.5v-10M13 13.5V6" />,
  terminal: <path d="M2.5 3.5h11v9h-11zM5 6.5l2 1.5-2 1.5M8.5 10.5H11" />,
  sliders: <path d="M2.5 5h6M11.5 5h2M2.5 11h2M7.5 11h6M9.5 3v4M5.5 9v4" />,
  logout: <path d="M6.5 3H3.5a1 1 0 00-1 1v8a1 1 0 001 1h3M10 5.5L12.5 8 10 10.5M12.5 8h-6" />,
  shield: <path d="M8 2l5 2v4c0 3-2.2 5-5 6-2.8-1-5-3-5-6V4zM5.8 8l1.6 1.6 3-3.2" />,
  star: <path d="M8 2l1.8 3.7 4 .6-2.9 2.8.7 4L8 11.2 4.4 13l.7-4L2.2 6.3l4-.6z" />,
  menu: <path d="M2.5 4.5h11M2.5 8h11M2.5 11.5h11" />,
  chevron: <path d="M6 3.5L10.5 8 6 12.5" />,
  'x-circle': (
    <>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M5.8 5.8l4.4 4.4M10.2 5.8l-4.4 4.4" />
    </>
  ),
  'chevron-right': <path d="M6 3.5L10.5 8 6 12.5" />,
  'chevron-down': <path d="M3.5 6L8 10.5 12.5 6" />,
  selector: <path d="M5 6.5l3-3 3 3M5 9.5l3 3 3-3" />,
  sidebar: <path d="M2.5 3.5h11v9h-11zM6 3.5v9" />,
  book: (
    <path d="M8 4.5C6.8 3.5 5 3 2.5 3v9.5c2.5 0 4.3.5 5.5 1.5 1.2-1 3-1.5 5.5-1.5V3C11 3 9.2 3.5 8 4.5zM8 4.5V14" />
  ),
  user: (
    <>
      <circle cx="8" cy="5.5" r="2.5" />
      <path d="M3 13.5c.5-2.5 2.5-3.8 5-3.8s4.5 1.3 5 3.8" />
    </>
  ),
  org: <path d="M3.5 13.5V3h6v10.5M9.5 6.5h3v7M2.5 13.5h11M5.5 5.5h2M5.5 8h2M5.5 10.5h2" />,
  command: (
    <path d="M5.5 5.5h5v5h-5zM5.5 5.5V4A1.5 1.5 0 104 5.5zM10.5 5.5V4A1.5 1.5 0 1112 5.5zM5.5 10.5V12A1.5 1.5 0 114 10.5zM10.5 10.5V12a1.5 1.5 0 101.5-1.5z" />
  ),
  info: (
    <>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M8 7.5v3.5M8 5.2v.3" />
    </>
  ),
  help: (
    <>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M6.4 6.3a1.7 1.7 0 113 1c-.6.6-1.4.9-1.4 1.9M8 11.3v.2" />
    </>
  ),
  list: <path d="M5.5 4h8M5.5 8h8M5.5 12h8M2.5 4h.01M2.5 8h.01M2.5 12h.01" />,
  more: <path d="M3.5 8h.01M8 8h.01M12.5 8h.01" strokeWidth={2.25} />,
  expand: <path d="M9.5 2.5h4v4M6.5 13.5h-4v-4M13.5 2.5L9 7M2.5 13.5L7 9" />,
  link: (
    <path d="M6.5 9.5a2.5 2.5 0 003.5 0l2.5-2.5a2.5 2.5 0 00-3.5-3.5L8 4.5M9.5 6.5a2.5 2.5 0 00-3.5 0L3.5 9a2.5 2.5 0 003.5 3.5L8 11.5" />
  ),
  code: <path d="M5.5 4.5L2 8l3.5 3.5M10.5 4.5L14 8l-3.5 3.5M9 3l-2 10" />,
  dollar: (
    <>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M8 4.5v7M9.8 6.3C9.4 5.7 8.8 5.4 8 5.4c-.9 0-1.7.5-1.7 1.2s.7 1 1.7 1.2 1.7.5 1.7 1.3c0 .7-.8 1.2-1.7 1.2-.8 0-1.4-.3-1.8-.9" />
    </>
  ),
  infinity: (
    <path d="M8 8C6.9 6.3 5.8 5.4 4.6 5.4a2.6 2.6 0 000 5.2C5.8 10.6 6.9 9.7 8 8zM8 8c1.1 1.7 2.2 2.6 3.4 2.6a2.6 2.6 0 000-5.2C10.2 5.4 9.1 6.3 8 8z" />
  ),
  bell: <path d="M4 11V7a4 4 0 118 0v4l1 1.5H3zM6.5 14h3" />,
  key: (
    <>
      <circle cx="5" cy="8" r="2.5" />
      <path d="M7.5 8H14M11.5 8v2.5M14 8v1.5" />
    </>
  ),
  home: <path d="M2.5 7.5L8 2.5l5.5 5M4 6.5V13h8V6.5M6.75 13V9.5h2.5V13" />,
  logs: <path d="M3 3.5h10M3 6.5h6M3 9.5h10M3 12.5h7" />,
  trend: <path d="M2.5 11.5l3.5-4 2.5 2.5 5-6M10 4h3.5v3.5" />,
  refresh: <path d="M13 8a5 5 0 10-1.6 3.7M13 3.5V8H8.5" />,
  plus: <path d="M8 3v10M3 8h10" />,
  minus: <path d="M3 8h10" />,
  pencil: (
    <path d="M3 13l.6-2.8 6.9-6.9a1.3 1.3 0 011.9 0l.3.3a1.3 1.3 0 010 1.9l-6.9 6.9zM9.4 4.4l2.2 2.2" />
  ),
  undo: <path d="M6 3L2.8 6.2 6 9.4M3 6.2h6.6a3.4 3.4 0 010 6.8H6.5" />,
  fit: <path d="M2.5 6V2.5H6M10 2.5h3.5V6M13.5 10v3.5H10M6 13.5H2.5V10" />,
  bolt: <path d="M8.8 1.8L3.8 9h3.6l-.4 5.2L12.2 7H8.4z" />,
  filter: <path d="M2.5 3.5h11l-4.2 5v4l-2.6 1v-5z" />,
  'filter-off': <path d="M7 3.5h6.5l-3.2 3.8M5.2 6.7l1.5 1.8v5l2.6-1V10M2.5 2.5l11 11" />,
  commit: <path d={`${ring(8, 8, 2.5)}M1.5 8h4M10.5 8h4`} />,
  spark: (
    <path d="M7 2.5l1.2 3.3 3.3 1.2-3.3 1.2L7 11.5 5.8 8.2 2.5 7l3.3-1.2zM12.5 10.5l.5 1.5 1.5.5-1.5.5-.5 1.5-.5-1.5-1.5-.5 1.5-.5z" />
  ),
  browser: <path d="M2.5 3h11v10h-11zM2.5 6h11M4.5 4.5h.01M6.5 4.5h.01M6 9.5l1.4 1.4 2.6-2.8" />,
  flask: <path d="M6.5 2.5v4L3.2 12a1.3 1.3 0 001.1 2h7.4a1.3 1.3 0 001.1-2L9.5 6.5v-4M5.5 2.5h5M5 10h6" />,
  play: <path d="M5 3.5l7 4.5-7 4.5z" />,
  table: <path d="M2.5 3.5h11v9h-11zM2.5 6.5h11M2.5 9.5h11M6.5 6.5v6" />,
  image: (
    <>
      <rect x="2.5" y="3" width="11" height="10" rx="1.5" />
      <path d="M3 11l3-3 2.5 2.5L10.5 8.5 13 11M10.5 5.8h.01" />
    </>
  ),
  pointer: <path d="M3 3l10 3.8-4.4 1.8L6.8 13z" />,
  stop: <rect x="4" y="4" width="8" height="8" rx="1.5" />,
  pause: <path d="M5.5 3.5v9M10.5 3.5v9" />,
  folder: (
    <path d="M2 4.5A1.5 1.5 0 013.5 3h2.75L8 4.75h4.5A1.5 1.5 0 0114 6.25v5.25a1.5 1.5 0 01-1.5 1.5h-9A1.5 1.5 0 012 11.5z" />
  ),
  file: <path d="M4 2.5h5l3 3v8H4zM9 2.5v3h3" />,
  'file-added': (
    <>
      <rect x="2.5" y="2.5" width="11" height="11" rx="2" />
      <path d="M8 5.5v5M5.5 8h5" />
    </>
  ),
  'file-removed': (
    <>
      <rect x="2.5" y="2.5" width="11" height="11" rx="2" />
      <path d="M5.5 8h5" />
    </>
  ),
  'file-modified': (
    <>
      <rect x="2.5" y="2.5" width="11" height="11" rx="2" />
      <circle cx="8" cy="8" r="1.75" fill="currentColor" stroke="none" />
    </>
  ),
  'file-renamed': (
    <>
      <rect x="2.5" y="2.5" width="11" height="11" rx="2" />
      <path d="M5.5 8h5M8.5 6l2 2-2 2" />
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
    role={label ? 'img' : undefined}
    aria-label={label}
    aria-hidden={label ? undefined : true}
  >
    {paths[name]}
  </svg>
)
