export const LOGO = {
  viewBox: '0 0 16 16',
  bars: 'M3 13V9h2.5v4zM6.75 13V6h2.5v7zM10.5 13V3h2.5v10z',
} as const

const INK = '3 3 10 10'

type LogoProps = { size?: number; flush?: boolean }

/** The product mark: three ascending bars; ink follows currentColor. With `flush` it has no room of its own around the bars, so it lines up with text. */
export const Logo = ({ size = 24, flush = false }: LogoProps) => (
  <svg width={size} height={size} viewBox={flush ? INK : LOGO.viewBox} aria-hidden className="logo">
    <path d={LOGO.bars} fill="currentColor" />
  </svg>
)

export const WORDMARK = 'mitoshi'

/** The product name as text so it uses the loaded display face. */
export const Wordmark = () => <span className="wordmark">{WORDMARK}</span>
