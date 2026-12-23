import { duration, plural } from '../../lib/format'
import { ratesOver } from '../../lib/rates'
import { refClassOf } from '../../lib/refClass'
import { DEPENDABOT, streamOf, updateOf } from '../../lib/workflow'
import { hasResult } from '../../model/conclusion'
import type { RunSummary } from '../../model/types'
import { isFailed } from '../fleet/derive'
import { percentile } from './derive'

export const MIN_EPISODES = 2
export const TOP_FLAKY = 5

const endedAt = (r: RunSummary): number => Date.parse(r.created_at) + Math.max(0, r.duration_s) * 1000

export type Episode = {
  repo: string
  workflow: string
  stream: string
  update?: string
  startedAt: number
  endedAt: number | null
  seconds: number | null
}

const startOf = (r: RunSummary): Omit<Episode, 'endedAt' | 'seconds'> => {
  const update = r.workflow === DEPENDABOT ? updateOf(r.title) : null
  return {
    repo: r.repo,
    workflow: r.workflow,
    stream: streamOf(r),
    startedAt: endedAt(r),
    ...(update ? { update: update.text } : {}),
  }
}

/** Red spells of the default branch per workflow: from the first failed run to the next success; a spell with no success yet is open.
 * Each update of Dependabot is followed on its own: `stream` tells them apart and `update` says which one it is. */
export const redEpisodes = (runs: RunSummary[]): Episode[] => {
  const groups = new Map<string, RunSummary[]>()
  for (const r of runs) {
    if (refClassOf(r) !== 'default' || !hasResult(r)) continue
    const key = `${r.repo}\u0000${streamOf(r)}`
    groups.set(key, [...(groups.get(key) ?? []), r])
  }
  const out: Episode[] = []
  for (const group of groups.values()) {
    let open: Omit<Episode, 'endedAt' | 'seconds'> | null = null
    for (const r of group.toSorted((a, b) => endedAt(a) - endedAt(b))) {
      if (isFailed(r)) {
        open ??= startOf(r)
      } else if (open) {
        const end = endedAt(r)
        out.push({ ...open, endedAt: end, seconds: Math.max(0, (end - open.startedAt) / 1000) })
        open = null
      }
    }
    if (open) out.push({ ...open, endedAt: null, seconds: null })
  }
  return out.toSorted((a, b) => a.startedAt - b.startedAt)
}

/** The workflows whose default branch is red now, the one that broke first at the top. */
export const redNow = (runs: RunSummary[]): Episode[] => {
  const red = new Map<string, Episode>()
  for (const e of redEpisodes(runs)) {
    const key = `${e.repo}\u0000${e.workflow}`
    if (e.endedAt === null && !red.has(key)) red.set(key, e)
  }
  return [...red.values()]
}

export type DefaultHealth = {
  finished: number
  green: number
  ratePct: number | null
  red: boolean | null
  redSince: number | null
  redWorkflows: string[]
}

/** Success rate over the settled default-branch runs and whether the branch is red now, from each workflow's latest settled run. */
export const defaultHealth = (runs: RunSummary[]): DefaultHealth => {
  const settled = runs.filter((r) => refClassOf(r) === 'default' && hasResult(r))
  const rates = ratesOver(settled)
  const latest = new Map<string, RunSummary>()
  for (const r of settled) {
    const key = `${r.repo}\u0000${streamOf(r)}`
    const seen = latest.get(key)
    if (!seen || endedAt(r) > endedAt(seen)) latest.set(key, r)
  }
  const open = redNow(runs)
  return {
    finished: rates.of,
    green: rates.passed,
    ratePct: rates.passedPct,
    red: settled.length === 0 ? null : [...latest.values()].some(isFailed),
    redSince: open.length === 0 ? null : Math.min(...open.map((e) => e.startedAt)),
    redWorkflows: open.map((e) => e.workflow).toSorted((a, b) => a.localeCompare(b)),
  }
}

const NO_RESULT = 'No result on a default branch'

/** `runs` are the runs of default branches that passed or failed, which the spells were read from. */
export type TimeToGreen = {
  runs: number
  closed: number
  open: number
  medianS: number | null
  enough: boolean
  longestS: number | null
}

/** The median time to green over closed red spells; `enough` is false below `MIN_EPISODES` closed spells. */
export const timeToGreen = (runs: RunSummary[]): TimeToGreen => {
  const episodes = redEpisodes(runs)
  const closed = episodes.flatMap((e) => (e.seconds === null ? [] : [e.seconds]))
  const enough = closed.length >= MIN_EPISODES
  return {
    runs: runs.filter((r) => refClassOf(r) === 'default' && hasResult(r)).length,
    closed: closed.length,
    open: episodes.length - closed.length,
    medianS: enough
      ? percentile(
          closed.toSorted((a, b) => a - b),
          50,
        )
      : null,
    enough,
    longestS: closed.length === 0 ? null : Math.max(...closed),
  }
}

/** A time to green on a tile: the time, or in two words how the default branches stand while there is none, with what it was read from. */
export const greenTile = (g: TimeToGreen): { sub: string } & ({ value: string } | { words: string }) => {
  const still = g.open > 0 ? `, ${g.open} still red` : ''
  if (g.runs === 0) return { value: 'n/a', sub: NO_RESULT }
  if (g.enough)
    return { value: duration(g.medianS), sub: `The middle one of ${g.closed} recoveries${still}` }
  if (g.closed > 0)
    return { value: 'n/a', sub: `Only ${g.closed} recovery so far, it needs ${MIN_EPISODES}${still}` }
  return g.open > 0
    ? { words: 'Still red', sub: `${plural(g.open, 'workflow')} did not pass again yet` }
    : { words: 'Never red', sub: 'No default branch failed in this range' }
}

export type FlakyWorkflow = { workflow: string; flaky: number; finished: number; ratePct: number }

export type Flaky = {
  finished: number
  flaky: number
  ratePct: number | null
  prsHit: number
  rerunMinutes: number
  top: FlakyWorkflow[]
}

/** Flake rate (finished runs that passed only on a rerun), the pull requests those hit, rerun minutes and the workflows that flake most. */
export const flakyOf = (runs: RunSummary[]): Flaky => {
  const finished = runs.filter(hasResult)
  const flaky = finished.filter((r) => r.attempt > 1 && r.conclusion === 'success')
  const branches = new Set(
    flaky.filter((r) => refClassOf(r) === 'pr' && r.branch).map((r) => `${r.repo}\u0000${r.branch ?? ''}`),
  )
  const rerunSeconds = runs
    .filter((r) => r.status === 'completed' && r.attempt > 1)
    .reduce((sum, r) => sum + Math.max(0, r.duration_s), 0)
  const total = new Map<string, number>()
  for (const r of finished) total.set(r.workflow, (total.get(r.workflow) ?? 0) + 1)
  const hits = new Map<string, number>()
  for (const r of flaky) hits.set(r.workflow, (hits.get(r.workflow) ?? 0) + 1)
  const top = [...hits]
    .map(([workflow, n]): FlakyWorkflow => {
      const all = total.get(workflow) ?? n
      return { workflow, flaky: n, finished: all, ratePct: (100 * n) / all }
    })
    .toSorted((a, b) => b.flaky - a.flaky || b.ratePct - a.ratePct || a.workflow.localeCompare(b.workflow))
    .slice(0, TOP_FLAKY)
  return {
    finished: finished.length,
    flaky: flaky.length,
    ratePct: finished.length === 0 ? null : (100 * flaky.length) / finished.length,
    prsHit: branches.size,
    rerunMinutes: rerunSeconds / 60,
    top,
  }
}

export type Waste = {
  cancelled: number
  cancelledMinutes: number
  skipped: number
  rerunMinutes: number
}

/** What the range spent without a result: cancelled runs (count and minutes), skipped runs (counted, they bill nothing) and rerun minutes. */
export const wasteOf = (runs: RunSummary[]): Waste => {
  const cancelled = runs.filter((r) => r.status === 'completed' && r.conclusion === 'cancelled')
  return {
    cancelled: cancelled.length,
    cancelledMinutes: cancelled.reduce((sum, r) => sum + Math.max(0, r.duration_s), 0) / 60,
    skipped: runs.filter((r) => r.status === 'completed' && r.conclusion === 'skipped').length,
    rerunMinutes: flakyOf(runs).rerunMinutes,
  }
}

export type InFlight = { queued: number; running: number }

/** Runs waiting for a runner and runs executing, from their status. */
export const inFlightOf = (runs: RunSummary[]): InFlight => ({
  queued: runs.filter((r) => r.status === 'queued' || r.status === 'waiting' || r.status === 'pending')
    .length,
  running: runs.filter((r) => r.status === 'in_progress').length,
})
