import { duration, pct, usd } from '../../format'
import { fixed, getPrefs, localeOf } from '../../prefs'
import type { AxisKind } from '../chartKit'

const count = (v: number): string =>
  (Number.isInteger(v) ? v : Number(v.toFixed(1))).toLocaleString(localeOf(getPrefs()))

const seconds = (v: number): string => {
  if (v > 0 && v < 0.1) return `${fixed(v * 1000, v < 0.001 ? 1 : 0)}ms`
  return v > 0 && v < 10 && !Number.isInteger(v) ? `${fixed(v, 1)}s` : duration(v)
}

/** A value in full, as a tooltip, a readout and a table write it. */
export const exact = (kind: AxisKind, v: number): string => {
  if (kind === 'seconds') return seconds(v)
  if (kind === 'percent') return pct(v, 1)
  if (kind === 'usd') return usd(v)
  return count(v)
}

/** Whether a value was measured: a finite number, not a gap. */
export const measured = (v: number | null | undefined): v is number =>
  typeof v === 'number' && Number.isFinite(v)
