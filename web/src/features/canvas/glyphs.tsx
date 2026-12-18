import type { ReactNode } from 'react'

export type GlyphName =
  | 'plus'
  | 'minus'
  | 'fit'
  | 'stack'
  | 'unstack'
  | 'collapse'
  | 'chevron'
  | 'flow-right'
  | 'flow-down'
  | 'collapse-all'
  | 'no-samples'
  | 'canvas'
  | 'timeline'
  | 'fullscreen'
  | 'exit-full'

const paths: Record<GlyphName, ReactNode> = {
  plus: <path d="M8 3.5v9M3.5 8h9" />,
  minus: <path d="M3.5 8h9" />,
  fit: <path d="M2.5 6V3.5H5M11 3.5h2.5V6M13.5 10v2.5H11M5 12.5H2.5V10" />,
  stack: (
    <>
      <rect x="2.5" y="5.5" width="8" height="8" rx="1.5" />
      <path d="M5.5 3h6.5a1.5 1.5 0 011.5 1.5V11" />
    </>
  ),
  unstack: (
    <>
      <rect x="2.5" y="2.5" width="4.5" height="4.5" rx="1" />
      <rect x="9" y="2.5" width="4.5" height="4.5" rx="1" />
      <rect x="2.5" y="9" width="4.5" height="4.5" rx="1" />
      <rect x="9" y="9" width="4.5" height="4.5" rx="1" />
    </>
  ),
  collapse: <path d="M4 10l4-4 4 4" />,
  chevron: <path d="M6 4l4 4-4 4" />,
  'flow-right': (
    <>
      <rect x="1.5" y="5.5" width="3.5" height="5" rx="1" />
      <rect x="11" y="5.5" width="3.5" height="5" rx="1" />
      <path d="M5 8h6" />
    </>
  ),
  'flow-down': (
    <>
      <rect x="5.5" y="1.5" width="5" height="3.5" rx="1" />
      <rect x="5.5" y="11" width="5" height="3.5" rx="1" />
      <path d="M8 5v6" />
    </>
  ),
  'collapse-all': <path d="M4 6.5l4-4 4 4M4 13l4-4 4 4" />,
  'no-samples': <path d="M1.5 8.5h2.5M6.75 8.5h2.5M12 8.5h2.5" />,
  canvas: (
    <>
      <rect x="1.5" y="6" width="4" height="4" rx="1" />
      <rect x="10.5" y="2" width="4" height="4" rx="1" />
      <rect x="10.5" y="10" width="4" height="4" rx="1" />
      <path d="M5.5 8H8M8 8V4h2.5M8 8v4h2.5" />
    </>
  ),
  timeline: <path d="M2 4.5h6M5 8h8M3.5 11.5h7" />,
  fullscreen: <path d="M9.5 2.5h4v4M13.5 2.5L9 7M6.5 13.5h-4v-4M2.5 13.5L7 9" />,
  'exit-full': <path d="M13.5 6.5h-4v-4M9.5 6.5l4-4M2.5 9.5h4v4M6.5 9.5l-4 4" />,
}

export const Glyph = ({ name, size = 16 }: { name: GlyphName; size?: number }) => (
  <svg
    className="icon"
    width={size}
    height={size}
    viewBox="0 0 16 16"
    fill="none"
    stroke="currentColor"
    strokeWidth={1.5}
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden
  >
    {paths[name]}
  </svg>
)
