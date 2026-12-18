import type { Variables } from '../../app/variables'
import type { Severity } from '../../model/types'
import type { DetectorGroup, FindingGroup, InsightTotals } from './types'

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
