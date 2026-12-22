import type { Axis, Series } from '../../lib/chart'
import { DAY, zoneOffset } from '../../lib/chart/chartKit'
import { moveOf, shareOf, type Move } from './derive'
import type { FleetInterface, FleetPoint, FleetRepo } from './types'

type Workflow = Pick<FleetRepo, 'repo' | 'workflow'>

/** The most lines that one chart draws; the list beside it has every workflow. */
export const MOST_LINES = 8

export const measures = ['use', 'problems'] as const
/** What the chart over time shows: the share of controls in use, or accessibility problems. */
export type Measure = (typeof measures)[number]

/** What one workflow is told apart by, in a list, a chart and a map of colours. */
export const keyOf = (w: Workflow): string => `${w.repo} ${w.workflow}`

/** The name of a workflow: with its repository unless all are of one. */
export const workflowName = (w: Workflow, fleet: boolean): string =>
  fleet ? [w.repo, w.workflow].filter(Boolean).join(' · ') : w.workflow || w.repo

const weight = (r: FleetRepo): number => r.latest?.total?.controls ?? 0

/** The colour of each workflow that is drawn: the ones with the most controls, coloured in the order of their names, so that a new number never changes a colour. */
export const colorsOf = (repos: readonly FleetRepo[]): ReadonlyMap<string, string> =>
  new Map(
    repos
      .toSorted((a, b) => weight(b) - weight(a))
      .slice(0, MOST_LINES)
      .toSorted((a, b) => keyOf(a).localeCompare(keyOf(b)))
      .map((r, i) => [keyOf(r), `var(--viz-${i + 1})`]),
  )

const dayAt = (day: string): number => Date.parse(`${day}T00:00:00Z`)

const axisOf = (days: readonly number[], zone: string): Axis => {
  const [first, last] = [Math.min(...days), Math.max(...days)]
  const [early, late] = [zoneOffset(first, zone), zoneOffset(last, zone)]
  const from = first - early + Math.max(0, early - late)
  return { from, to: from + (last - first) + DAY }
}

const valueOf: Record<Measure, (p: FleetPoint) => number | null> = {
  use: (p) => (p.share === null ? null : 100 * p.share),
  problems: (p) => p.problems,
}

/** The measures that some run of the time range has. */
export const measured = (trend: readonly FleetPoint[]): Measure[] =>
  measures.filter((m) => trend.some((p) => valueOf[m](p) !== null))

/** The lines of a measure, one for each drawn workflow with a value for each day that has a run, on the days of the reader's time zone; null without any. */
export const linesOf = (
  { repos, trend }: Pick<FleetInterface, 'repos' | 'trend'>,
  measure: Measure,
  fleet: boolean,
  zone: string,
): { axis: Axis; series: Series[] } | null => {
  const points = trend.filter((p) => valueOf[measure](p) !== null && Number.isFinite(dayAt(p.day)))
  if (points.length === 0) return null
  const days = points.map((p) => dayAt(p.day))
  const first = Math.min(...days)
  const length = Math.round((Math.max(...days) - first) / DAY) + 1
  const colors = colorsOf(repos)
  const series = repos.flatMap((r) => {
    const color = colors.get(keyOf(r))
    const own = points.filter((p) => keyOf(p) === keyOf(r))
    if (!color || own.length === 0) return []
    const values = Array.from<number | null>({ length }).fill(null)
    for (const p of own) values[Math.round((dayAt(p.day) - first) / DAY)] = valueOf[measure](p)
    return [{ key: keyOf(r), label: workflowName(r, fleet), color, values }]
  })
  return { axis: axisOf(days, zone), series }
}

/** One workflow with its newest run, how far its share moved over the time range, and its colour in the chart. */
export type Newest = FleetRepo & { move: Move | null; color: string | null }

const shareNow = (r: FleetRepo): number => shareOf(r.latest?.total ?? null) ?? 101

/** The newest run of each workflow, the smallest share of controls in use first; those without an interface file are last. */
export const newestOf = (repos: readonly FleetRepo[]): Newest[] => {
  const colors = colorsOf(repos)
  return repos
    .toSorted((a, b) => shareNow(a) - shareNow(b) || keyOf(a).localeCompare(keyOf(b)))
    .map((r) =>
      Object.assign({}, r, {
        move: moveOf(r.latest?.total ?? null, r.first),
        color: colors.get(keyOf(r)) ?? null,
      }),
    )
}
