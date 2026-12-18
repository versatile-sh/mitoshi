export const Logo = ({ size = 24 }: { size?: number }) => (
  <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden className="logo">
    <rect x="0.5" y="0.5" width="15" height="15" rx="3.5" className="logo-plate" />
    <path d="M3 13V9h2.5v4zM6.75 13V6h2.5v7zM10.5 13V3h2.5v10z" className="logo-bars" />
  </svg>
)
