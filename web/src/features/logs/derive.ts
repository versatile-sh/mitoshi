import { href } from '../../app/route'
import type { Variables } from '../../app/variables'
import { getPrefs, localeOf } from '../../lib/prefs'
import { pad } from '../../model/read'
import type { TimeBucket } from '../../lib/chart/buckets'
import { bucketSize, dayLabel, floorTo, zoneOffset } from '../../lib/chart/chartKit'
import type { TimeSeriesProps } from '../../lib/chart'
import { inRun } from '../context/target'
import { parseQuery, type Field, type Term } from './query'
import type { FacetCount, HistogramBucket, LogLine } from './types'

const lower = (s: string): string => s.toLowerCase()

const fieldValue = (l: LogLine, f: Field): string => (f === 'run' ? String(l.run_id) : l[f])

const fieldMatches = (l: LogLine, t: Term & { field: Field }): boolean => {
  const have = lower(fieldValue(l, t.field))
  const want = lower(t.value)
  return t.field === 'level' || t.field === 'run' ? have === want : have.includes(want)
}

const termMatches = (l: LogLine, t: Term): boolean =>
  t.field === null ? lower(l.text).includes(lower(t.value)) : fieldMatches(l, { ...t, field: t.field })

/** A line matches when every field has at least one of its positive values, every free text appears, and no negated term hits. */
export const matchesTerms = (l: LogLine, terms: Term[]): boolean => {
  for (const t of terms) if (t.negate && termMatches(l, t)) return false
  const positive = terms.filter((t) => !t.negate)
  const byField = new Map<Field | null, Term[]>()
  for (const t of positive) byField.set(t.field, [...(byField.get(t.field) ?? []), t])
  for (const [field, group] of byField) {
    const hit = field === null ? group.every((t) => termMatches(l, t)) : group.some((t) => termMatches(l, t))
    if (!hit) return false
  }
  return true
}

export const filterLines = (lines: LogLine[], query: string): LogLine[] => {
  const terms = parseQuery(query)
  return terms.length === 0 ? lines : lines.filter((l) => matchesTerms(l, terms))
}

const oneOf = (picked: string[], value: string): boolean => picked.length === 0 || picked.includes(value)

export const narrowByVariables = (lines: LogLine[], v: Variables): LogLine[] =>
  v.repo.length === 0 && v.workflow.length === 0
    ? lines
    : lines.filter((l) => oneOf(v.repo, l.repo) && oneOf(v.workflow, l.workflow))

export type FacetValue = { value: string; count: number }

export const FACET_LIMIT = 10

export const FACET_TOP = 5

/** Splits the values of one field into the ones shown and how many stay behind the "show more" control. */
export const splitFacet = (
  values: FacetCount[],
  expanded: boolean,
  top = FACET_TOP,
): { shown: FacetCount[]; more: number } => {
  const more = Math.max(0, values.length - top)
  return { shown: expanded ? values : values.slice(0, top), more }
}

/** The fields whose most frequent values stand beside the lines, in that order. */
export const facetFields = ['level', 'repo', 'workflow', 'job', 'step'] as const satisfies readonly Field[]

export type FacetField = (typeof facetFields)[number]

export const facetValues = (lines: LogLine[], field: Field, limit: number): FacetValue[] => {
  const counts = new Map<string, number>()
  for (const l of lines) {
    const v = fieldValue(l, field)
    counts.set(v, (counts.get(v) ?? 0) + 1)
  }
  return [...counts]
    .map(([value, count]) => ({ value, count }))
    .toSorted((a, b) => b.count - a.count || a.value.localeCompare(b.value))
    .slice(0, limit)
}

export type Bucket = TimeBucket & { total: number; errors: number }

export const bucketize = (lines: LogLine[], from: number, to: number, count: number): Bucket[] => {
  const span = Math.max(1, to - from)
  const size = span / count
  const buckets: Bucket[] = Array.from({ length: count }, (_, i) => ({
    start: from + i * size,
    end: from + (i + 1) * size,
    total: 0,
    errors: 0,
  }))
  for (const l of lines) {
    const at = Date.parse(l.t)
    if (at < from || at > to) continue
    const b = buckets[Math.min(count - 1, Math.floor((at - from) / size))]
    if (!b) continue
    b.total += 1
    if (l.level === 'error') b.errors += 1
  }
  return buckets
}

const roundFrame = (
  from: number,
  to: number,
  zone: string,
): { start: number; size: number; count: number } => {
  const size = bucketSize(Math.max(1, to - from))
  const start = floorTo(from, size, zone)
  return { start, size, count: Math.max(1, Math.ceil((to - start) / size)) }
}

/** Buckets of a round width over [from, to]: the smallest step that keeps at most 48 buckets, the first one starting on a wall-clock boundary of `zone`. */
export const bucketsOver = (lines: LogLine[], from: number, to: number, zone: string): Bucket[] => {
  const { start, size, count } = roundFrame(from, to, zone)
  return bucketize(lines, start, start + count * size, count)
}

/** Moves server buckets onto the round buckets of [from, to], each into the one that holds its midpoint, so totals and errors are kept exactly. */
export const rebin = (served: Bucket[], from: number, to: number, zone: string): Bucket[] => {
  const { start, size, count } = roundFrame(from, to, zone)
  const out: Bucket[] = Array.from({ length: count }, (_, i) => ({
    start: start + i * size,
    end: start + (i + 1) * size,
    total: 0,
    errors: 0,
  }))
  for (const s of served) {
    const at = Math.min(count - 1, Math.max(0, Math.floor(((s.start + s.end) / 2 - start) / size)))
    const b = out[at]
    if (!b) continue
    b.total += s.total
    b.errors += s.errors
  }
  return out
}

export const extent = (lines: LogLine[]): { from: number; to: number } => {
  const times = lines.map((l) => Date.parse(l.t))
  const from = Math.min(...times)
  const to = Math.max(...times)
  return times.length === 0 ? { from: 0, to: 1 } : { from, to: to === from ? from + 1000 : to }
}

export const lineKey = (l: LogLine): string => `${l.t}|${l.run_id}|${l.attempt}|${l.job}|${l.step}|${l.text}`

/** The address of the job a line came from, or of the line in the log of that job where its number is known. */
export const runOf = (line: LogLine, n = line.n): string => {
  const run = { repo: line.repo, id: line.run_id, attempt: line.attempt }
  const job = line.job_id
  if (job === undefined) return href({ name: 'run', ...run })
  return n ? inRun({ job, line: n }, run) : href({ name: 'run', ...run, job })
}

/** A line as people read it: without the marker GitHub puts before an error, a warning or a group. */
export const readable = (text: string): string => text.replace(/^##\[[a-z]{1,20}\]/, '')

export const firstLine = (text: string): { head: string; more: number } => {
  const rows = text.split('\n')
  return { head: rows[0] ?? '', more: rows.length - 1 }
}

/** The clock time of a moment in the timezone of the preferences, or in `zone` when given. */
export const timeOfDay = (ms: number, seconds: boolean, zone = getPrefs().timezone): string => {
  const d = new Date(ms + zoneOffset(ms, zone))
  return `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}${seconds ? `:${pad(d.getUTCSeconds())}` : ''}`
}

/** The day and the clock time of a moment, to the second. */
export const stampOf = (ms: number, zone: string): string =>
  `${dayLabel(ms, zone)}, ${timeOfDay(ms, true, zone)}`

/** Counts the way the number preferences write them. */
export const formatCount = (n: number): string => n.toLocaleString(localeOf(getPrefs()))

const noun = (n: number, one: string, many: string): string => `${formatCount(n)} ${n === 1 ? one : many}`

export const linesLabel = (n: number): string => noun(n, 'line', 'lines')

export const errorsLabel = (n: number): string => noun(n, 'error', 'errors')

/** How many further lines a line has, for the end of its row. */
export const moreLabel = (n: number): string => `+${noun(n, 'line', 'lines')}`

/** How many lines are here, and of how many when the search found more than it hands out. */
export const loadedLabel = (loaded: number, total: number): string =>
  total > loaded ? `${formatCount(loaded)} of ${formatCount(total)}` : formatCount(loaded)

type Drawn = Pick<TimeSeriesProps, 'axis' | 'size' | 'series'>

/** The buckets as the bars of a chart: the errors, and the other lines on top of them. */
export const barsOf = (buckets: readonly Bucket[]): Drawn => {
  const [first] = buckets
  const last = buckets.at(-1)
  const errors = buckets.reduce((n, b) => n + b.errors, 0)
  const others = buckets.reduce((n, b) => n + b.total, 0) - errors
  return {
    axis: { from: first?.start ?? 0, to: last?.end ?? 1 },
    size: first ? first.end - first.start : 1,
    series: [
      {
        key: 'errors',
        label: 'Errors',
        color: 'var(--failure)',
        values: buckets.map((b) => b.errors),
        total: formatCount(errors),
      },
      {
        key: 'others',
        label: 'Other lines',
        color: 'var(--accent)',
        values: buckets.map((b) => b.total - b.errors),
        total: formatCount(others),
      },
    ].filter((s) => s.values.some((n) => n > 0)),
  }
}

/** Turns the server histogram into the buckets the chart draws; the last bucket is as wide as the one before. */
export const bucketsFromHistogram = (h: HistogramBucket[]): Bucket[] => {
  const starts = h.map((b) => Date.parse(b.t))
  const width = starts.length > 1 ? (starts[starts.length - 1] ?? 0) - (starts[starts.length - 2] ?? 0) : 1000
  return h.map((b, i) => ({
    start: starts[i] ?? 0,
    end: starts[i + 1] ?? (starts[i] ?? 0) + width,
    total: b.count,
    errors: b.errors,
  }))
}
