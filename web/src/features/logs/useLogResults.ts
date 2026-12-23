import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { rangeSeconds, useTimeRange, type TimeRange } from '../../app/range'
import { useVariables } from '../../app/variables'
import { dayLabel } from '../../lib/chart/chartKit'
import { useNow } from '../../lib/now'
import { usePrefs } from '../../lib/prefs'
import type { useLogs } from './api'
import {
  bucketsFromHistogram,
  bucketsOver,
  extent,
  FACET_LIMIT,
  facetFields,
  facetValues,
  filterLines,
  narrowByVariables,
  rebin,
} from './derive'
import { entriesOf, type Entry } from './entries'
import { countsOthers } from './scope'

type Span = { from: number; to: number }

const spanOf = (time: TimeRange, now: number): Span =>
  time.kind === 'custom'
    ? { from: Date.parse(time.from), to: Date.parse(time.to) }
    : { from: now - rangeSeconds[time.preset] * 1000, to: now }

const severalDays = (entries: readonly Entry[], zone: string): boolean => {
  const days = [entries[0], entries.at(-1)].flatMap((e) => (e ? [dayLabel(Date.parse(e.line.t), zone)] : []))
  return days[0] !== days.at(-1)
}

/** What an answer of the search shows: its lines newest first, how many match in all, the most frequent values of each field and the lines over time. A server counts every match; without one the loaded lines are counted. */
export const useLogResults = (query: string, { data, readAt }: ReturnType<typeof useLogs>) => {
  const vars = useVariables()
  const time = useTimeRange()
  const demo = useConfig().mode === 'demo'
  const { timezone: zone } = usePrefs()
  const mounted = useNow(null)
  const now = readAt ?? mounted
  const entries = useMemo(() => {
    const found = narrowByVariables(data?.lines ?? [], vars)
    return entriesOf(demo ? filterLines(found, query) : found)
  }, [data, vars, query, demo])
  const lines = useMemo(() => entries.map((e) => e.line), [entries])
  const counted =
    !demo && data !== undefined && data.histogram.length > 0 && !countsOthers(data.fields, vars) ? data : null
  const facets = useMemo(
    () =>
      counted?.fields ?? Object.fromEntries(facetFields.map((f) => [f, facetValues(lines, f, FACET_LIMIT)])),
    [counted, lines],
  )
  const buckets = useMemo(() => {
    const span = spanOf(time, now)
    if (counted) return rebin(bucketsFromHistogram(counted.histogram), span.from, span.to, zone)
    const { from, to } = demo && lines.length > 0 ? extent(lines) : span
    return bucketsOver(lines, from, to, zone)
  }, [counted, lines, demo, time, now, zone])
  const dated = useMemo(() => severalDays(entries, zone), [entries, zone])
  return { entries, lines, total: counted?.total ?? lines.length, facets, buckets, dated, zone }
}

export type LogResults = ReturnType<typeof useLogResults>
