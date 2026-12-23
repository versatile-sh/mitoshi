import type { TimeBucket } from '../../lib/chart/buckets'
import { duration, plural } from '../../lib/format'
import { percentile } from '../../lib/stats'
import { hasResult } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'

/** How many workflows have a line of their own. */
export const OWN_LINES = 3

/** The usual time of the runs of one workflow, or of several together, over the range and in each interval; null where none passed or failed. */
export type DurationLine = { names: string[]; usual: number | null; values: (number | null)[] }

/** The runs of another period, cut into their own intervals, and how far it lies before the present one. */
export type Earlier = { previous: readonly RunSummary[]; buckets: readonly TimeBucket[]; shiftMs: number }

/** The name of the workflow that a run counts for. */
export type NameOf = (run: RunSummary) => string

const byWorkflow: NameOf = (r) => r.workflow

type Runs = readonly RunSummary[]

const usualOf = (runs: Runs): number | null =>
  percentile(
    runs.map((r) => r.duration_s).toSorted((a, b) => a - b),
    50,
  )

const lineOf = (names: string[], runs: Runs, buckets: readonly TimeBucket[]): DurationLine => {
  const held: RunSummary[][] = buckets.map(() => [])
  for (const r of runs) {
    const at = Date.parse(r.created_at)
    held[buckets.findLastIndex((b) => b.start <= at)]?.push(r)
  }
  return { names, usual: usualOf(runs), values: held.map(usualOf) }
}

const grouped = (runs: Runs, nameOf: NameOf): Map<string, RunSummary[]> => {
  const groups = new Map<string, RunSummary[]>()
  for (const r of runs) {
    if (!hasResult(r)) continue
    const name = nameOf(r)
    const own = groups.get(name)
    if (own) own.push(r)
    else groups.set(name, [r])
  }
  return groups
}

/** Whether the runs that passed or failed are of more than one workflow, so that one usual time would mix them. */
export const isMixed = (runs: Runs, nameOf: NameOf = byWorkflow): boolean => {
  const first = runs.find(hasResult)
  return first !== undefined && runs.some((r) => hasResult(r) && nameOf(r) !== nameOf(first))
}

/** A line for each of the workflows that ran most, the slowest first, and one for the others together. */
export const durationLines = (
  runs: Runs,
  buckets: readonly TimeBucket[],
  nameOf: NameOf = byWorkflow,
): { own: DurationLine[]; rest: DurationLine | null } => {
  const groups = [...grouped(runs, nameOf)].toSorted(
    ([a, x], [b, y]) => y.length - x.length || a.localeCompare(b),
  )
  const rest = groups.slice(OWN_LINES)
  return {
    own: groups
      .slice(0, OWN_LINES)
      .map(([name, set]) => lineOf([name], set, buckets))
      .toSorted((a, b) => (b.usual ?? 0) - (a.usual ?? 0)),
    rest:
      rest.length === 0
        ? null
        : lineOf(
            rest.map(([name]) => name),
            rest.flatMap(([, set]) => set),
            buckets,
          ),
  }
}

/** The line of each name in an earlier period, its intervals laid over the present ones. */
export const earlierLines = (
  names: readonly string[],
  { previous, buckets, shiftMs }: Earlier,
  now: readonly TimeBucket[],
  nameOf: NameOf = byWorkflow,
): DurationLine[] => {
  const groups = grouped(previous, nameOf)
  const from = now.map((b) => {
    const middle = (b.start + b.end) / 2 - shiftMs
    return buckets.findIndex((p) => p.start <= middle && middle < p.end)
  })
  return names.map((name) => {
    const line = lineOf([name], groups.get(name) ?? [], buckets)
    return { ...line, values: from.map((i) => line.values[i] ?? null) }
  })
}

const NAMED = 8

/** The name of a line, and for several workflows together which ones they are. */
export const nameOfLine = ({ names }: DurationLine): { label: string; tip?: string } => {
  const [first = '', ...more] = names
  if (more.length === 0) return { label: first }
  const left = names.length - NAMED
  return {
    label: `${names.length} others`,
    tip: `${names.slice(0, NAMED).join(', ')}${left > 0 ? ` and ${plural(left, 'more workflow')}` : ''}`,
  }
}

/** What the name of a workflow says on hover: its usual time over the range, and over the previous period while the two are compared. */
export const usualText = (line: DurationLine, before?: DurationLine): string => {
  const now = `Usually ${duration(line.usual)} in this range`
  if (!before) return now
  return before.usual === null
    ? `${now}, no run passed or failed in the previous period`
    : `${now}, ${duration(before.usual)} in the previous period`
}
