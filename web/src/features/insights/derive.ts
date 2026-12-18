import type { RunSummary, Severity } from '../../model/types'
import { newestFirst } from '../fleet/derive'
import type { DetectorGroup, InsightFinding, InsightTotals, RunTarget } from './types'

const rank: Record<Severity, number> = { critical: 4, high: 3, medium: 2, low: 1, info: 0 }

export const MAX_PER_REPO = 3
export const MAX_RUNS = 8

/** The runs to analyse: finished runs only, those already known to have findings first, newest first, capped per repository and overall. */
export const pickRuns = (runs: RunSummary[], perRepo = MAX_PER_REPO, total = MAX_RUNS): RunTarget[] => {
  const done = newestFirst(runs.filter((x) => x.status === 'completed'))
  const ordered = [...done.filter((x) => x.findings > 0), ...done.filter((x) => x.findings === 0)]
  const taken = new Map<string, number>()
  const picked: RunTarget[] = []
  for (const r of ordered) {
    if (picked.length >= total) break
    const n = taken.get(r.repo) ?? 0
    if (n >= perRepo) continue
    taken.set(r.repo, n + 1)
    picked.push({ repo: r.repo, id: r.id, attempt: r.attempt })
  }
  return picked
}

/** Drops a finding already seen for the same run id and finding id. */
export const dedupeFindings = (findings: InsightFinding[]): InsightFinding[] => {
  const seen = new Set<string>()
  return findings.filter((f) => {
    const key = `${f.repo}#${f.run_id}#${f.id}`
    if (seen.has(key)) return false
    seen.add(key)
    return true
  })
}

const savedSeconds = (f: InsightFinding): number => f.savings.seconds ?? 0

const bySeverityThenSavings = (a: InsightFinding, b: InsightFinding): number =>
  rank[b.severity] - rank[a.severity] || savedSeconds(b) - savedSeconds(a) || a.id.localeCompare(b.id)

/** One group per detector with its count, repositories, top severity and savings, biggest savings first. */
export const groupByDetector = (findings: InsightFinding[]): DetectorGroup[] => {
  const groups = new Map<string, InsightFinding[]>()
  for (const f of findings) groups.set(f.detector, [...(groups.get(f.detector) ?? []), f])
  return [...groups]
    .map(([detector, list]): DetectorGroup => {
      const sorted = list.toSorted(bySeverityThenSavings)
      return {
        detector,
        count: list.length,
        repos: [...new Set(list.map((f) => f.repo))].toSorted((a, b) => a.localeCompare(b)),
        severity: sorted[0]?.severity ?? 'info',
        seconds: list.reduce((n, f) => n + savedSeconds(f), 0),
        usd: list.reduce((n, f) => n + (f.savings.usd ?? 0), 0),
        findings: sorted,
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
