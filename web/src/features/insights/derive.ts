import type { Variables } from '../../app/variables'
import type { Severity } from '../../model/types'
import type { DetectorGroup, FindingGroup, Insight, InsightTotals, Trend } from './types'

const rank: Record<Severity, number> = { critical: 4, high: 3, medium: 2, low: 1, info: 0 }

const oneOf = (picked: string[], value: string): boolean => picked.length === 0 || picked.includes(value)

export const narrowGroups = (groups: FindingGroup[], v: Variables): FindingGroup[] =>
  v.repo.length === 0 && v.workflow.length === 0
    ? groups
    : groups.filter((g) => oneOf(v.repo, g.repo) && oneOf(v.workflow, g.workflow))

const bySeverityThenSavings = (a: FindingGroup, b: FindingGroup): number =>
  rank[b.severity] - rank[a.severity] ||
  b.saving_s - a.saving_s ||
  a.repo.localeCompare(b.repo) ||
  a.target.localeCompare(b.target)

/** One group per detector with its occurrences, repositories, top severity and savings, biggest savings first. */
export const groupByDetector = (groups: FindingGroup[]): DetectorGroup[] => {
  const byDetector = new Map<string, FindingGroup[]>()
  for (const g of groups) byDetector.set(g.detector, [...(byDetector.get(g.detector) ?? []), g])
  return [...byDetector]
    .map(([detector, list]): DetectorGroup => {
      const sorted = list.toSorted(bySeverityThenSavings)
      return {
        detector,
        count: list.reduce((n, g) => n + g.count, 0),
        repos: [...new Set(list.map((g) => g.repo))].toSorted((a, b) => a.localeCompare(b)),
        severity: sorted[0]?.severity ?? 'info',
        seconds: list.reduce((n, g) => n + g.saving_s, 0),
        usd: list.reduce((n, g) => n + g.saving_usd, 0),
        groups: sorted,
      }
    })
    .toSorted((a, b) => b.seconds - a.seconds || b.count - a.count || a.detector.localeCompare(b.detector))
}

export const totalsOf = (groups: DetectorGroup[]): InsightTotals => ({
  findings: groups.reduce((n, g) => n + g.count, 0),
  detectors: groups.length,
  seconds: groups.reduce((n, g) => n + g.seconds, 0),
  usd: groups.reduce((n, g) => n + g.usd, 0),
})

const confidenceRank: Record<string, number> = { low: 0, medium: 1, high: 2 }

const lowest = (a: string, b: string): string => {
  const ra = confidenceRank[a]
  const rb = confidenceRank[b]
  if (ra === undefined) return b
  return rb !== undefined && rb < ra ? b : a
}

const trendRank: Trend[] = ['rising', 'new', 'steady', 'falling']

const worseTrend = (a: Trend, b: Trend): Trend => (trendRank.indexOf(a) <= trendRank.indexOf(b) ? a : b)

const sumOrNull = (a: number | null, b: number | null): number | null =>
  a === null && b === null ? null : (a ?? 0) + (b ?? 0)

const insightKey = (g: FindingGroup): string => `${g.repo}\u0000${g.detector}\u0000${g.target}`

const merge = (acc: Insight, g: FindingGroup): Insight => {
  const bigger = g.worst.saving_s > acc.worst.saving_s
  return {
    ...acc,
    workflows: acc.workflows.includes(g.workflow) ? acc.workflows : [...acc.workflows, g.workflow],
    title: bigger ? g.title : acc.title,
    severity: rank[g.severity] > rank[acc.severity] ? g.severity : acc.severity,
    confidence: lowest(acc.confidence, g.confidence),
    count: acc.count + g.count,
    runs: acc.runs + g.runs,
    savingS: acc.savingS + g.saving_s,
    savingUsd: acc.savingUsd + g.saving_usd,
    perWeekS: sumOrNull(acc.perWeekS, g.per_week_s),
    perWeekUsd: sumOrNull(acc.perWeekUsd, g.per_week_usd),
    basisDays: Math.max(acc.basisDays, g.basis_days),
    firstSeen: g.first_seen < acc.firstSeen ? g.first_seen : acc.firstSeen,
    lastSeen: g.last_seen > acc.lastSeen ? g.last_seen : acc.lastSeen,
    trend: worseTrend(acc.trend, g.trend),
    isNew: acc.isNew && g.new === true,
    worst: bigger ? g.worst : acc.worst,
    occurrence: bigger ? g.occurrence : acc.occurrence,
  }
}

const start = (g: FindingGroup): Insight => ({
  key: insightKey(g),
  detector: g.detector,
  target: g.target,
  repo: g.repo,
  workflows: [g.workflow],
  title: g.title,
  severity: g.severity,
  confidence: g.confidence,
  count: g.count,
  runs: g.runs,
  savingS: g.saving_s,
  savingUsd: g.saving_usd,
  perWeekS: g.per_week_s,
  perWeekUsd: g.per_week_usd,
  basisDays: g.basis_days,
  firstSeen: g.first_seen,
  lastSeen: g.last_seen,
  trend: g.trend,
  isNew: g.new === true,
  worst: g.worst,
  occurrence: g.occurrence,
  impactS: 0,
})

const byRank = (a: Insight, b: Insight): number =>
  Number(b.severity === 'critical') - Number(a.severity === 'critical') ||
  b.impactS - a.impactS ||
  rank[b.severity] - rank[a.severity] ||
  b.count - a.count ||
  a.key.localeCompare(b.key)

/** Findings that repeat across workflows of one repository merged into one insight, ranked by the time they cost: critical first, then per-week time, or observed time when no week was observed. */
export const rankInsights = (groups: FindingGroup[]): Insight[] => {
  const merged = new Map<string, Insight>()
  for (const g of groups) {
    const have = merged.get(insightKey(g))
    merged.set(insightKey(g), have ? merge(have, g) : start(g))
  }
  const list = [...merged.values()]
  for (const i of list) i.impactS = i.perWeekS ?? i.savingS
  return list.toSorted(byRank)
}
