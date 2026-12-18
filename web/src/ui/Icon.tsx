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
  | 'chevron'
  | 'x-circle'
  | 'folder'
  | 'box'
  | 'layers'
  | 'cloud'
  | 'globe'
  | 'bolt'
  | 'wrench'
  | 'flask'
  | 'phone'
  | 'users'
  | 'lock'
  | 'bug'
  | 'tag'
  | 'server'
  | 'heart'
  | 'dollar'
  | 'mail'
  | 'spark'
  | 'stop'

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
  filter: <path d="M2.5 3.5h11l-4.2 5v4l-2.6 1v-5z" />,
  commit: (
    <>
      <circle cx="8" cy="8" r="2.5" />
      <path d="M1.5 8h4M10.5 8h4" />
    </>
  ),
  folder: <path d="M2.5 4.5a1 1 0 011-1h3L8 5h4.5a1 1 0 011 1v6.5a1 1 0 01-1 1h-9a1 1 0 01-1-1z" />,
  box: <path d="M8 2l5.5 3v6L8 14l-5.5-3V5zM2.5 5L8 8l5.5-3M8 8v6" />,
  layers: <path d="M8 2.5l6 3-6 3-6-3zM2 8.5l6 3 6-3M2 11.5l6 3 6-3" />,
  cloud: <path d="M4.5 12.5a3 3 0 01-.4-5.97 4 4 0 017.7 1.1 2.5 2.5 0 01-.3 4.87z" />,
  globe: (
    <>
      <circle cx="8" cy="8" r="5.75" />
      <path d="M2.25 8h11.5M8 2.25c1.8 1.6 2.7 3.5 2.7 5.75S9.8 12.15 8 13.75C6.2 12.15 5.3 10.25 5.3 8S6.2 3.85 8 2.25z" />
    </>
  ),
  bolt: <path d="M9 2L3.5 9h4L7 14l5.5-7h-4z" />,
  wrench: (
    <path d="M10.5 2.5a3.5 3.5 0 00-3.3 4.7l-4.7 4.7a1.4 1.4 0 002 2l4.7-4.7a3.5 3.5 0 004.7-3.3l-2.2 2.2-2-.5-.5-2 2.2-2.2z" />
  ),
  flask: <path d="M6.5 2.5h3M7 2.5v4L3.5 12.3a1 1 0 00.9 1.5h7.2a1 1 0 00.9-1.5L9 6.5v-4M5 10h6" />,
  phone: (
    <>
      <rect x="4.5" y="1.75" width="7" height="12.5" rx="1.5" />
      <path d="M7 12h2" />
    </>
  ),
  users: (
    <>
      <circle cx="6" cy="5.5" r="2.25" />
      <path d="M1.75 13c.4-2.2 2.1-3.3 4.25-3.3s3.85 1.1 4.25 3.3M10.5 3.5a2.25 2.25 0 010 4.4M12 9.9c1.2.5 2 1.5 2.25 3.1" />
    </>
  ),
  lock: (
    <>
      <rect x="3.5" y="7" width="9" height="6.5" rx="1.5" />
      <path d="M5.5 7V5a2.5 2.5 0 015 0v2" />
    </>
  ),
  bug: (
    <path d="M8 13.5c-2 0-3.25-1.5-3.25-3.5V8.5a3.25 3.25 0 016.5 0V10c0 2-1.25 3.5-3.25 3.5zM8 5.25V13.5M4.75 8.5H2.5M11.25 8.5h2.25M5 5L3.5 3.5M11 5l1.5-1.5M4.75 11.25L3 12.5M11.25 11.25L13 12.5" />
  ),
  tag: <path d="M2.5 2.5h5.2l6 6a1 1 0 010 1.4l-4 4a1 1 0 01-1.4 0l-5.8-5.8zM5.5 5.5h.01" />,
  server: (
    <>
      <rect x="2.5" y="2.5" width="11" height="4.5" rx="1" />
      <rect x="2.5" y="9" width="11" height="4.5" rx="1" />
      <path d="M5 4.75h.01M5 11.25h.01" />
    </>
  ),
  heart: <path d="M8 13.5S2.5 10 2.5 6.2A2.9 2.9 0 018 4.8a2.9 2.9 0 015.5 1.4C13.5 10 8 13.5 8 13.5z" />,
  dollar: (
    <path d="M8 2v12M10.8 5.2c-.5-1-1.5-1.5-2.8-1.5-1.6 0-2.8.8-2.8 2s1.2 1.7 2.8 2 2.8.8 2.8 2-1.2 2-2.8 2c-1.4 0-2.4-.6-2.9-1.6" />
  ),
  mail: (
    <>
      <rect x="2" y="3.5" width="12" height="9" rx="1.5" />
      <path d="M2.5 5l5.5 4 5.5-4" />
    </>
  ),
  spark: (
    <path d="M7 2.5l1.2 3.3 3.3 1.2-3.3 1.2L7 11.5 5.8 8.2 2.5 7l3.3-1.2zM12.5 10.5l.5 1.5 1.5.5-1.5.5-.5 1.5-.5-1.5-1.5-.5 1.5-.5z" />
  ),
  stop: <rect x="4" y="4" width="8" height="8" rx="1.5" />,
}

export const isIconName = (name: string): name is IconName => Object.hasOwn(paths, name)

/** The glyphs a person may pick for a category, in the order the picker shows them. */
export const categoryIcons: readonly IconName[] = [
  'folder',
  'repo',
  'box',
  'layers',
  'server',
  'disk',
  'cloud',
  'globe',
  'phone',
  'code',
  'terminal',
  'branch',
  'workflow',
  'cpu',
  'bolt',
  'wrench',
  'flask',
  'bug',
  'shield',
  'lock',
  'key',
  'users',
  'chart',
  'bell',
  'mail',
  'dollar',
  'tag',
  'heart',
  'flag',
  'book',
  'home',
  'org',
]

/** The glyph a stored name stands for; a name this build does not know falls back to the folder. */
export const iconOr = (name: string): IconName => (isIconName(name) ? name : 'folder')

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
