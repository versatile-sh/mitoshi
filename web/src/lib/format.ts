const pad = (n: number) => String(n).padStart(2, '0')

export const duration = (s: number | null | undefined): string => {
  if (s == null || !Number.isFinite(s)) return '–'
  const v = Math.max(0, Math.round(s))
  if (v < 60) return `${v}s`
  const m = Math.floor(v / 60)
  if (m < 60) return `${m}m ${pad(v % 60)}s`
  return `${Math.floor(m / 60)}h ${pad(m % 60)}m`
}

export const signedDuration = (s: number): string =>
  `${s > 0 ? '+' : s < 0 ? '−' : '±'}${duration(Math.abs(s))}`

export const pct = (v: number | null | undefined, digits = 0): string =>
  v == null || !Number.isFinite(v) ? '–' : `${v.toFixed(digits)}%`

export const signedPct = (v: number): string => `${v > 0 ? '+' : v < 0 ? '−' : '±'}${Math.abs(v).toFixed(0)}%`

export const bytes = (b: number | null | undefined): string => {
  if (b == null || b < 0) return '–'
  const u = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = b
  while (v >= 1024 && i < u.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(v >= 10 || i === 0 ? 0 : 1)} ${u[i]}`
}

export const usd = (v: number | null | undefined): string => (v == null ? '–' : `$${v.toFixed(2)}`)

export const ratio = (v: number): string => `${v.toFixed(2)}×`

export const relative = (iso: string, now: number): string => {
  const s = Math.round((now - Date.parse(iso)) / 1000)
  if (s < 45) return 'just now'
  if (s < 3600) return `${Math.round(s / 60)} min ago`
  if (s < 86400) return `${Math.round(s / 3600)} h ago`
  return `${Math.round(s / 86400)} d ago`
}

export const clock = (iso: string): string => {
  const d = new Date(iso)
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export const shortSha = (sha?: string): string => (sha ? sha.slice(0, 7) : '')

export const metric = (m: { v: number; u: string }): string => {
  switch (m.u) {
    case 's':
      return duration(m.v)
    case 'ms':
      return `${m.v.toFixed(0)} ms`
    case 'pct':
      return pct(m.v, 1)
    case 'ratio':
      return ratio(m.v)
    case 'bytes':
      return bytes(m.v)
    case 'bps':
      return `${bytes(m.v)}/s`
    case 'usd':
      return usd(m.v)
    default:
      return `${Number.isInteger(m.v) ? m.v : m.v.toFixed(2)}${m.u === 'count' ? '' : ` ${m.u}`}`
  }
}
