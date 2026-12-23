import { useMemo } from 'react'
import { instantAt, zoneOffset } from '../lib/chart/chartKit'
import { getPrefs } from '../lib/prefs'
import { replaceSearch, useSearch } from './urlState'

export const ranges = ['1h', '6h', '24h', '7d', '14d', '30d'] as const
export type Range = (typeof ranges)[number]

export type TimeRange = { kind: 'preset'; preset: Range } | { kind: 'custom'; from: string; to: string }

export const DEFAULT_RANGE: Range = '24h'

/** What the sample data covers, whatever range is asked for. */
export const SAMPLE_RANGE: Range = '14d'

export const defaultRange = (): Range => {
  const stored = getPrefs().range
  return ranges.find((r) => r === stored) ?? DEFAULT_RANGE
}

const PARAM = 'range'

export const rangeLabel: Record<Range, string> = {
  '1h': 'Last 1 hour',
  '6h': 'Last 6 hours',
  '24h': 'Last 24 hours',
  '7d': 'Last 7 days',
  '14d': 'Last 14 days',
  '30d': 'Last 30 days',
}

export const rangeSeconds: Record<Range, number> = {
  '1h': 3600,
  '6h': 21_600,
  '24h': 86_400,
  '7d': 604_800,
  '14d': 1_209_600,
  '30d': 2_592_000,
}

export const isRange = (v: unknown): v is Range => ranges.some((r) => r === v)

const validIso = (v: string | null): v is string => v !== null && Number.isFinite(Date.parse(v))

export const readTimeRange = (search: string): TimeRange => {
  const q = new URLSearchParams(search)
  const v = q.get(PARAM)
  if (v === 'custom') {
    const from = q.get('from')
    const to = q.get('to')
    if (validIso(from) && validIso(to) && Date.parse(from) < Date.parse(to))
      return { kind: 'custom', from, to }
  }
  if (isRange(v)) return { kind: 'preset', preset: v }
  return { kind: 'preset', preset: q.has('demo') ? SAMPLE_RANGE : defaultRange() }
}

export const writeTimeRange = (q: URLSearchParams, t: TimeRange): void => {
  q.delete('from')
  q.delete('to')
  if (t.kind === 'custom') {
    q.set(PARAM, 'custom')
    q.set('from', t.from)
    q.set('to', t.to)
  } else q.set(PARAM, t.preset)
}

const edgeLabel = (iso: string): string =>
  new Date(iso).toLocaleString(undefined, {
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
    ...(getPrefs().timezone === 'local' ? {} : { timeZone: getPrefs().timezone }),
  })

/** An instant as a date field shows it, by the clock of a time zone. */
export const fieldOf = (ms: number, zone: string): string =>
  new Date(ms + zoneOffset(ms, zone)).toISOString().slice(0, 16)

/** The instant that a date field names by the clock of a time zone; not a number while the field is not filled in. */
export const instantOf = (field: string, zone: string): number => {
  const wall = Date.parse(`${field}Z`)
  return Number.isNaN(wall) ? wall : instantAt(wall, zone)
}

export const timeLabel = (t: TimeRange): string =>
  t.kind === 'preset' ? rangeLabel[t.preset] : `${edgeLabel(t.from)} to ${edgeLabel(t.to)}`

export const timeShort = (t: TimeRange): string => (t.kind === 'preset' ? t.preset : 'custom')

export type TimeQuery = { since: string; until?: string }

export const timeQuery = (t: TimeRange): TimeQuery =>
  t.kind === 'preset' ? { since: t.preset } : { since: t.from, until: t.to }

export const inTimeRange = (iso: string, t: TimeRange, now: number): boolean => {
  const at = Date.parse(iso)
  if (t.kind === 'custom') return at >= Date.parse(t.from) && at <= Date.parse(t.to)
  return now - at <= rangeSeconds[t.preset] * 1000
}

export const setTimeRange = (t: TimeRange): void => replaceSearch((q) => writeTimeRange(q, t))

export const useTimeRange = (): TimeRange => {
  const search = useSearch()
  return useMemo(() => readTimeRange(search), [search])
}
