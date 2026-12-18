export const LOGO = {
  viewBox: '0 0 16 16',
  paths: ['M3 13V9h2.5v4zM6.75 13V6h2.5v7zM10.5 13V3h2.5v10z'],
} as const

type LogoProps = { size?: number; plate?: boolean }

/** The product mark: one inline SVG built from the LOGO constant, single colour (currentColor) unless `plate` is set. */
export const Logo = ({ size = 24, plate = false }: LogoProps) => (
  <svg
    width={size}
    height={size}
    viewBox={LOGO.viewBox}
    aria-hidden
    className={plate ? 'logo is-plate' : 'logo'}
  >
    {plate ? <rect x="0.5" y="0.5" width="15" height="15" rx="3.5" className="logo-plate" /> : null}
    {LOGO.paths.map((d) => (
      <path key={d} d={d} className="logo-ink" />
    ))}
  </svg>
)

export const WORDMARK = 'mitoshi'

/** The product name as text so it uses the loaded display face. */
export const Wordmark = () => <span className="wordmark">{WORDMARK}</span>
