import type { AxisKind } from '../../lib/chart'
import type { PanelAnswer } from './types'
import { duration } from '../../lib/format'

const kinds: Record<string, AxisKind> = {
  s: 'seconds',
  seconds: 'seconds',
  percent: 'percent',
  '%': 'percent',
  usd: 'usd',
}

/** The kind of axis for the unit that a panel answers with. */
export const panelKind = (unit: string): AxisKind => kinds[unit] ?? 'count'

/** How many runs of the range are still being read. */
export const unread = (a: PanelAnswer | undefined): number => {
  const c = a?.coverage
  return c ? Math.max(0, c.runs_considered - c.runs_analysed - c.runs_failed) : 0
}

const usd = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 2 })

/** A value of a panel in its unit, a dash when there is none. */
export const panelText = (v: number | null, unit: string): string => {
  if (v === null) return '-'
  switch (panelKind(unit)) {
    case 'seconds':
      return duration(v)
    case 'percent':
      return `${Math.round(v * 10) / 10}%`
    case 'usd':
      return usd.format(v)
    default:
      return String(Math.round(v * 100) / 100)
  }
}
