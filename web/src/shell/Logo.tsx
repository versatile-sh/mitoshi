export const LOGO = {
  viewBox: '0 0 16 16',
  bars: 'M0 9 4 7V15H0ZM6 6 10 4V15H6ZM12 3 16 1V15H12Z',
} as const

type LogoProps = { size?: number }

/** The product mark: three ascending bars, inline from the LOGO constant; ink follows currentColor. */
export const Logo = ({ size = 24 }: LogoProps) => (
  <svg width={size} height={size} viewBox={LOGO.viewBox} aria-hidden className="logo">
    <path d={LOGO.bars} fill="currentColor" />
  </svg>
)

export const WORDMARK = 'mitoshi'

/** The product name as text so it uses the loaded display face. */
export const Wordmark = () => <span className="wordmark">{WORDMARK}</span>
