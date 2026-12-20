import { matchesRepo, matchesRun, type Variables } from '../../app/variables'
import type { RunSummary } from '../../model/types'
import { compareVerdict, previousSpan, type Span } from '../trends/compare'
import { isFinished, summarize, type Summary } from '../trends/derive'

/** Compares only when every selected repository has history spanning both windows. */
export const fleetBaseline = (
  all: RunSummary[],
  repos: string[],
  vars: Variables,
  window: Span,
  current: Summary,
): Summary | null => {
  const span = previousSpan(window)
  const oldest = new Map<string, number>()
  const prior = all.filter((run) => {
    const time = Date.parse(run.created_at)
    if (!Number.isFinite(time)) return false
    oldest.set(run.repo, Math.min(oldest.get(run.repo) ?? Infinity, time))
    return time >= span.from && time < span.to && matchesRun(run, vars)
  })
  const selected = repos.filter((repo) => matchesRepo(repo, vars))
  if (!selected.length) return null
  const oldestHeld = Math.max(...selected.map((repo) => oldest.get(repo) ?? Infinity))
  if (!Number.isFinite(oldestHeld)) return null
  const previous = summarize(prior)
  return compareVerdict({ current, previous, previousSpan: span, oldestHeld }).ok ? previous : null
}

const bands = [
  { label: 'Under 1 min', end: 60 },
  { label: '1–5 min', end: 300 },
  { label: '5–15 min', end: 900 },
  { label: '15–30 min', end: 1800 },
  { label: '30 min or more', end: Infinity },
]

/** Finished runs grouped into half-open duration bands with their share of the sample. */
export const durationBands = (runs: RunSummary[]) => {
  const done = runs.filter((run) => isFinished(run) && Number.isFinite(run.duration_s) && run.duration_s >= 0)
  return bands.map(({ label, end }, i) => {
    const start = bands[i - 1]?.end ?? 0
    const count = done.filter((run) => run.duration_s >= start && run.duration_s < end).length
    return { label, count, share: done.length ? (100 * count) / done.length : 0 }
  })
}
