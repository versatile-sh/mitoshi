import type { Axis, Series } from '../../lib/chart'
import { DAY, zoneOffset } from '../../lib/chart/chartKit'
import { shortRepo } from '../../lib/repo'
import { moveOf, shareOf, sumOf, type Move } from './derive'
import {
  severities,
  type Count,
  type FleetInterface,
  type FleetPoint,
  type FleetRepo,
  type FleetRule,
  type FleetView,
  type SeverityCount,
} from './types'

type Workflow = Pick<FleetRepo, 'repo' | 'workflow'>

/** The most lines that one chart draws; the list beside it has every workflow. */
export const MOST_LINES = 8

export const measures = ['use', 'problems'] as const
/** What the chart over time shows: the share of controls in use, or accessibility problems. */
export type Measure = (typeof measures)[number]

/** What one workflow is told apart by, in a list, a chart and a map of colours. */
export const keyOf = (w: Workflow): string => `${w.repo} ${w.workflow}`

/** What one view is told apart by among those of every workflow. */
export const viewKey = (v: Workflow & Pick<FleetView, 'view'>): string => `${keyOf(v)} ${v.view}`

/** What one rule is told apart by: two tools may call theirs the same. */
export const ruleKey = (r: Workflow & Pick<FleetRule, 'tool' | 'id'>): string =>
  `${keyOf(r)} ${r.tool} ${r.id}`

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

/** The lines of a measure, one for each drawn workflow with a value for each day that has a run, on the days of the reader's time zone; null without any. A repository of `org` is called by its name alone. */
export const linesOf = (
  { repos, trend }: Pick<FleetInterface, 'repos' | 'trend'>,
  measure: Measure,
  fleet: boolean,
  zone: string,
  org = '',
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
    const label = workflowName({ repo: shortRepo(r.repo, org), workflow: r.workflow }, fleet)
    return [{ key: keyOf(r), label, color, values }]
  })
  return { axis: axisOf(days, zone), series }
}

/** How far the share of controls in use moved from the first run of the time range to the newest, null when nobody would see it. */
export const moveOfRepo = (r: FleetRepo): Move | null => moveOf(r.latest?.total ?? null, r.first)

const shareNow = (r: FleetRepo): number => shareOf(r.latest?.total ?? null) ?? 101

/** The workflows with the smallest share of controls in use first; those without an interface file are last. */
export const byShare = (repos: readonly FleetRepo[]): FleetRepo[] =>
  repos.toSorted((a, b) => shareNow(a) - shareNow(b) || keyOf(a).localeCompare(keyOf(b)))

const together = (counts: readonly Count[]): Count | null =>
  counts.length === 0
    ? null
    : counts.reduce((a, b) => ({ controls: a.controls + b.controls, used: a.used + b.used }))

const added = (counts: readonly SeverityCount[]): SeverityCount[] =>
  [...severities, null].flatMap((severity) => {
    const count = sumOf(counts.filter((s) => s.severity === severity))
    return count > 0 ? [{ severity, count }] : []
  })

/** What the newest runs of the workflows say together; null where none of them says anything about it. `files` of them left an interface file, and the problems are those of `checked` views. */
export type Totals = {
  use: Count | null
  files: number
  move: Move | null
  unopened: number | null
  problems: SeverityCount[] | null
  checked: number
}

/** Adds up the newest runs. The move counts only the workflows whose first run can be compared with their newest. */
export const totalsOf = (repos: readonly FleetRepo[]): Totals => {
  const newest = repos.flatMap(({ latest, first }) => (latest ? [{ ...latest, first }] : []))
  const files = newest.flatMap((n) =>
    n.total ? [{ now: n.total, first: n.first, unopened: n.unopened }] : [],
  )
  const compared = files.flatMap(({ now, first }) => (first ? [{ now, first }] : []))
  const checked = newest.flatMap((n) => (n.problems ? [{ problems: n.problems, views: n.checked }] : []))
  return {
    use: together(files.map((f) => f.now)),
    files: files.length,
    move: moveOf(together(compared.map((c) => c.now)), together(compared.map((c) => c.first))),
    unopened: files.length > 0 ? files.reduce((n, f) => n + f.unopened, 0) : null,
    problems: checked.length > 0 ? added(checked.flatMap((c) => c.problems)) : null,
    checked: checked.reduce((n, c) => n + c.views, 0),
  }
}
