import type { Variables } from '../../app/variables'
import { fields, parseQuery, type Field, type Term } from './query'
import type { HistogramBucket, LogLine } from './types'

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

export const facetFields = fields.filter((f): f is Exclude<Field, 'run'> => f !== 'run')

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

export type Bucket = { from: number; to: number; total: number; errors: number }

export const bucketize = (lines: LogLine[], from: number, to: number, count: number): Bucket[] => {
  const span = Math.max(1, to - from)
  const size = span / count
  const buckets: Bucket[] = Array.from({ length: count }, (_, i) => ({
    from: from + i * size,
    to: from + (i + 1) * size,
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

export const extent = (lines: LogLine[]): { from: number; to: number } => {
  const times = lines.map((l) => Date.parse(l.t))
  const from = Math.min(...times)
  const to = Math.max(...times)
  return times.length === 0 ? { from: 0, to: 1 } : { from, to: to === from ? from + 1000 : to }
}

export const lineKey = (l: LogLine): string => `${l.t}|${l.run_id}|${l.job}|${l.step}|${l.text}`

export const firstLine = (text: string): { head: string; more: number } => {
  const rows = text.split('\n')
  return { head: rows[0] ?? '', more: rows.length - 1 }
}

const pad = (n: number): string => String(n).padStart(2, '0')

export const timeOfDay = (ms: number, seconds: boolean): string => {
  const d = new Date(ms)
  return `${pad(d.getHours())}:${pad(d.getMinutes())}${seconds ? `:${pad(d.getSeconds())}` : ''}`
}

/** Turns the server histogram into the buckets the chart draws; the last bucket is as wide as the one before. */
export const bucketsFromHistogram = (h: HistogramBucket[]): Bucket[] => {
  const starts = h.map((b) => Date.parse(b.t))
  const width = starts.length > 1 ? (starts[starts.length - 1] ?? 0) - (starts[starts.length - 2] ?? 0) : 1000
  return h.map((b, i) => ({
    from: starts[i] ?? 0,
    to: starts[i + 1] ?? (starts[i] ?? 0) + width,
    total: b.count,
    errors: b.errors,
  }))
}
