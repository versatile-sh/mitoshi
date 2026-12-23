import { pad } from '../model/read'
import { fixed, getPrefs, localeOf } from './prefs'

export const duration = (s: number | null | undefined): string => {
  if (s == null || !Number.isFinite(s)) return '–'
  const v = Math.max(0, Math.round(s))
  const style = getPrefs().durationFormat
  if (style === 'seconds') return `${v}s`
  if (style === 'clock') return `${Math.floor(v / 3600)}:${pad(Math.floor(v / 60) % 60)}:${pad(v % 60)}`
  if (v < 60) return `${v}s`
  const m = Math.floor(v / 60)
  if (m < 60) return `${m}m ${pad(v % 60)}s`
  return `${Math.floor(m / 60)}h ${pad(m % 60)}m`
}

/** A span that can last days: `3d 8h` from two days on, before that as every duration. */
export const span = (s: number): string => {
  if (s < 2 * 86_400) return duration(s)
  const hours = Math.round(s / 3600)
  return `${Math.floor(hours / 24)}d ${hours % 24}h`
}

export const signedDuration = (s: number): string =>
  `${s > 0 ? '+' : s < 0 ? '−' : '±'}${duration(Math.abs(s))}`

export const pct = (v: number | null | undefined, digits = 0): string =>
  v == null || !Number.isFinite(v) ? '–' : `${fixed(v, digits)}%`

/** A share with one decimal, or none at both ends; one too small for it is less than a tenth of a percent, and never reads as none. */
export const sharePct = (v: number): string =>
  v > 0 && v < 0.05 ? `<${pct(0.1, 1)}` : pct(v, v <= 0 || v >= 99.95 ? 0 : 1)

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
  return `${fixed(v, v >= 10 || i === 0 ? 0 : 1)} ${u[i]}`
}

export const usd = (v: number | null | undefined): string => (v == null ? '–' : `$${fixed(v, 2)}`)

export const ratio = (v: number): string => `${fixed(v, 2)}×`

/** Micro-dollars as dollars: four decimals under a cent, two above, so a cheap amount never reads as zero. */
export const microUsd = (micro: number): string => {
  const v = micro / 1_000_000
  return v > 0 && v < 0.01 ? `$${fixed(v, 4)}` : `$${fixed(v, 2)}`
}

/** A count with its thousands apart, `1,204`, in the number format the reader chose. */
export const count = (n: number): string =>
  Math.abs(n) < 1000 ? `${n}` : n.toLocaleString(localeOf(getPrefs()) ?? 'en-US')

/** A count with its noun, `1 run` or `3,000 runs`; the plural defaults to the noun and an s. */
export const plural = (n: number, one: string, many: string = `${one}s`): string =>
  `${count(n)} ${n === 1 ? one : many}`

/** A rough span for prose: seconds under 90 s, minutes under 90 min, then hours with one decimal. */
export const approx = (s: number): string => {
  if (s < 90) return `${Math.round(s)} s`
  if (s < 5400) return `${Math.round(s / 60)} min`
  return `${fixed(s / 3600, 1)} h`
}

/** A span at one unit, `42s` under a minute and `5m` above; for a footer that only needs the order of magnitude. */
export const compactDuration = (s: number): string => {
  const v = Math.max(0, Math.round(s))
  return v < 60 ? `${v}s` : `${Math.floor(v / 60)}m`
}

export const relative = (iso: string, now: number): string => {
  const s = Math.round((now - Date.parse(iso)) / 1000)
  if (s < 45) return 'just now'
  if (s < 3600) return `${Math.round(s / 60)} min ago`
  if (s < 86400) return `${Math.round(s / 3600)} h ago`
  return `${Math.round(s / 86400)} d ago`
}

/** How long ago an instant was in a few characters, `now`, `5m`, `3h` or `2d`, for a column too narrow for `relative`. */
export const relativeShort = (iso: string, now: number): string => {
  const s = Math.round((now - Date.parse(iso)) / 1000)
  if (!(s >= 45)) return 'now'
  if (s < 3600) return `${Math.round(s / 60)}m`
  if (s < 86400) return `${Math.round(s / 3600)}h`
  return `${Math.round(s / 86400)}d`
}

/** How long until an instant, `in 3 d`, or `expired` once it has passed. */
export const until = (iso: string, now: number): string => {
  const s = Math.round((Date.parse(iso) - now) / 1000)
  if (s <= 0) return 'expired'
  if (s < 3600) return `in ${Math.max(1, Math.round(s / 60))} min`
  if (s < 86400) return `in ${Math.round(s / 3600)} h`
  return `in ${Math.round(s / 86400)} d`
}

/** How long ago an instant was, or `never` when there is none. */
export const ago = (at: string | null | undefined, now: number, never = 'never'): string =>
  at ? relative(at, now) : never

export const clock = (iso: string): string => {
  const d = new Date(iso)
  const zone = getPrefs().timezone
  if (zone !== 'local')
    return new Intl.DateTimeFormat('en-GB', {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
      timeZone: zone,
    }).format(d)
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

/** A moment as a short date and time in the timezone chosen in the preferences. */
export const dateTime = (ms: number): string => {
  const zone = getPrefs().timezone
  return new Date(ms).toLocaleString(undefined, {
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
    ...(zone === 'local' ? {} : { timeZone: zone }),
  })
}

const stamps = new Map<string, Intl.DateTimeFormat>()

const stampIn = (zone: string): Intl.DateTimeFormat => {
  const made =
    stamps.get(zone) ??
    new Intl.DateTimeFormat(undefined, {
      dateStyle: 'medium',
      timeStyle: 'medium',
      hourCycle: 'h23',
      ...(zone === 'local' ? {} : { timeZone: zone }),
    })
  stamps.set(zone, made)
  return made
}

const stamp = (iso: string, zone: string): string => {
  const at = new Date(iso)
  return Number.isNaN(at.getTime()) ? String(at) : stampIn(zone).format(at)
}

/** An instant written out in full, in the timezone of the preferences and in UTC: the two lines behind a relative time. */
export const absoluteTime = (iso: string): { local: string; utc: string } => {
  const zone = getPrefs().timezone
  const name = zone === 'local' ? stampIn(zone).resolvedOptions().timeZone : zone
  return { local: `${stamp(iso, zone)} ${name}`, utc: `${stamp(iso, 'UTC')} UTC` }
}

/** A time as HH:MM in the time zone of the preferences. */
export const hhmm = (at: Date): string => clock(at.toISOString())
