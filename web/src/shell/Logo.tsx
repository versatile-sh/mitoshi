export const LOGO = {
  viewBox: '0 0 16 16',
  bars: 'M3 13V9h2.5v4zM6.75 13V6h2.5v7zM10.5 13V3h2.5v10z',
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
