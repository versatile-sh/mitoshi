import type { Severity } from '../../model/types'
import { csvOf, type CsvColumn } from '../fleet/csv'
import { plainTitle } from '../run/insight'
import { detectorNames, type FindingGroup, type FindingsCoverage, type Insight } from './types'

export type Savings = { seconds: number; usd: number }

/** What fixing the largest finding of each workflow wins back: per week once a day was observed (`weekly`), else over the range; `short` are the repositories observed for less than that. */
export type Headline = Savings & { weekly: boolean; short: string[] }

/** One bar of the savings: a detector or a repository. */
export type SavingsRow = Savings & { id: string }

const savingsOf = (g: FindingGroup, weekly: boolean): Savings =>
  weekly
    ? { seconds: g.per_week_s ?? 0, usd: g.per_week_usd ?? 0 }
    : { seconds: g.saving_s, usd: g.saving_usd }

/** Whether a week can be told: at least one repository was observed for a day or more. */
export const isWeekly = (groups: readonly FindingGroup[]): boolean =>
  groups.some((g) => g.per_week_s !== null)

const largestOfEach = (
  groups: readonly FindingGroup[],
  weekly: boolean,
  nameOf: (g: FindingGroup) => string,
): SavingsRow[] => {
  const largest = new Map<string, SavingsRow>()
  for (const g of groups) {
    const id = nameOf(g)
    const key = [id, g.repo, g.workflow].join('\u0000')
    const was = largest.get(key)
    const { seconds, usd } = savingsOf(g, weekly)
    largest.set(key, {
      id,
      seconds: Math.max(was?.seconds ?? 0, seconds),
      usd: Math.max(was?.usd ?? 0, usd),
    })
  }
  const sums = new Map<string, SavingsRow>()
  for (const l of largest.values()) {
    const sum = sums.get(l.id)
    sums.set(l.id, { id: l.id, seconds: (sum?.seconds ?? 0) + l.seconds, usd: (sum?.usd ?? 0) + l.usd })
  }
  return [...sums.values()]
}

/** The headline of the page. Findings of one workflow can cover the same minutes, so only its largest one counts. */
export const headlineOf = (groups: readonly FindingGroup[]): Headline => {
  const weekly = isWeekly(groups)
  const [total] = largestOfEach(groups, weekly, () => '')
  const observed = new Set(groups.filter((g) => g.per_week_s !== null).map((g) => g.repo))
  return {
    seconds: total?.seconds ?? 0,
    usd: total?.usd ?? 0,
    weekly,
    short: weekly ? [...new Set(groups.map((g) => g.repo))].filter((r) => !observed.has(r)) : [],
  }
}

/** The savings under one name, largest first, counted like the headline; what saves no time is left out. */
export const rankSavings = (
  groups: readonly FindingGroup[],
  nameOf: (g: FindingGroup) => string,
): SavingsRow[] =>
  largestOfEach(groups, isWeekly(groups), nameOf)
    .filter((r) => r.seconds > 0)
    .toSorted((a, b) => b.seconds - a.seconds || a.id.localeCompare(b.id))

export const bands = ['high', 'medium', 'low'] as const
/** The severities a list is narrowed to: critical counts as high, info as low. */
export type Band = (typeof bands)[number]

const bandOf: Record<Severity, Band> = {
  critical: 'high',
  high: 'high',
  medium: 'medium',
  low: 'low',
  info: 'low',
}

/** The filters of the fleet list, kept in the address of the page. */
export type InsightFilter = { severities: string[]; detectors: string[]; fresh: boolean }

export const noFilter: InsightFilter = { severities: [], detectors: [], fresh: false }

export const readInsightFilter = (q: URLSearchParams): InsightFilter => ({
  severities: q.getAll('severity').filter((v) => bands.some((b) => b === v)),
  detectors: q.getAll('detector').filter(Boolean),
  fresh: q.get('new') === '1',
})

/** Writes the given filters into the address; one at its default leaves nothing behind. */
export const writeInsightFilter = (q: URLSearchParams, next: Partial<InsightFilter>): void => {
  if (next.severities !== undefined) {
    q.delete('severity')
    for (const v of next.severities) q.append('severity', v)
  }
  if (next.detectors !== undefined) {
    q.delete('detector')
    for (const d of next.detectors) q.append('detector', d)
  }
  if (next.fresh !== undefined) {
    q.delete('new')
    if (next.fresh) q.set('new', '1')
  }
}

export const isFiltered = (f: InsightFilter): boolean =>
  f.severities.length > 0 || f.detectors.length > 0 || f.fresh

export const filterInsights = (list: readonly Insight[], f: InsightFilter): Insight[] =>
  list.filter(
    (i) =>
      (f.severities.length === 0 || f.severities.includes(bandOf[i.severity])) &&
      (f.detectors.length === 0 || f.detectors.includes(i.detector)) &&
      (!f.fresh || i.isNew),
  )

/** The coverage of the picked repositories alone; an answer that does not say it by repository stays whole. */
export const narrowCoverage = (c: FindingsCoverage, picked: readonly string[]): FindingsCoverage => {
  if (picked.length === 0 || c.repos.length === 0) return c
  const repos = c.repos.filter((r) => picked.includes(r.repo))
  const sum = (read: (r: (typeof repos)[number]) => number): number => repos.reduce((n, r) => n + read(r), 0)
  return {
    ...c,
    repos,
    runs_considered: sum((r) => r.analysed + r.failed + r.pending),
    runs_analysed: sum((r) => r.analysed),
    runs_failed: sum((r) => r.failed),
    runs_unread: sum((r) => r.unread),
    pending: sum((r) => r.pending),
    compared: sum((r) => r.compared),
  }
}

const columns: readonly CsvColumn<Insight>[] = [
  ['repository', (i) => i.repo],
  ['workflows', (i) => i.workflows.join(' ')],
  ['detector', (i) => i.detector],
  ['name', (i) => detectorNames[i.detector]],
  ['finding', (i) => (i.occurrence ? plainTitle(i.occurrence) : i.title)],
  ['severity', (i) => i.severity],
  ['confidence', (i) => i.confidence],
  ['new', (i) => (i.isNew ? 'yes' : 'no')],
  ['trend', (i) => i.trend],
  ['occurrences', (i) => i.count],
  ['runs', (i) => i.runs],
  ['week_saving_s', (i) => i.perWeekS],
  ['week_saving_usd', (i) => i.perWeekUsd],
  ['range_saving_s', (i) => i.savingS],
  ['range_saving_usd', (i) => i.savingUsd],
  ['observed_days', (i) => i.basisDays],
  ['first_seen', (i) => i.firstSeen],
  ['last_seen', (i) => i.lastSeen],
  ['worst_run', (i) => i.worst.url ?? String(i.worst.run_id)],
  ['what_to_do', (i) => i.occurrence?.action.text],
]

/** The insights of a list as CSV, in its order. */
export const insightsCsv = (list: readonly Insight[]): string => csvOf(columns, list)
