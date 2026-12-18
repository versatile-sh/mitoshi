export const LOGO = {
  viewBox: '0 0 64 64',
  crests: 'M2 54 14 16H20L32 33 44 16H50L62 54H50L44 34 32 51 20 34 14 54Z',
  dot: { cx: 32, cy: 14, r: 6 },
} as const

type LogoProps = { size?: number; plate?: boolean }

/** The product mark: the M of two crests and the live dot, inline from the LOGO constant; ink follows currentColor. */
export const Logo = ({ size = 24, plate = false }: LogoProps) => (
  <svg
    width={size}
    height={size}
    viewBox={LOGO.viewBox}
    aria-hidden
    className={plate ? 'logo is-plate' : 'logo'}
  >
    {plate ? <rect width="64" height="64" rx="14" className="logo-plate" /> : null}
    <g transform={plate ? 'translate(8 8) scale(0.75)' : undefined}>
      <path d={LOGO.crests} className="logo-ink" />
      <circle {...LOGO.dot} className="logo-dot" />
    </g>
  </svg>
)

export const WORDMARK = 'mitoshi'

/** The product name as text so it uses the loaded display face. */
export const Wordmark = () => <span className="wordmark">{WORDMARK}</span>
