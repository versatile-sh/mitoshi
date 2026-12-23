import { runIdLabel } from '../../lib/runName'
import type { ShareDatum, SparkPoint, Tone } from '../../ui'
import type { Outcome } from '../e2e/types'
import type { FlakyReport, FlakyTest, Observation } from './types'

/** The flip rate as a whole percent, with a floor of 1 so a rare flip never reads as zero. */
export const flipPct = (rate: number): string => `${rate > 0 ? Math.max(1, Math.round(rate * 100)) : 0}%`

/** The badge tone of a flip rate: half the commits or more is danger, 20% or more is a warning. */
export const flipTone = (rate: number): Tone => (rate >= 0.5 ? 'danger' : rate >= 0.2 ? 'warn' : 'neutral')

const isFailure = (o: Observation): boolean => o.status === 'failed' || o.status === 'error'

const grouped = <T>(all: readonly T[], keyOf: (one: T) => string): T[][] => {
  const groups = new Map<string, T[]>()
  for (const one of all) {
    const key = keyOf(one)
    const group = groups.get(key)
    if (group) group.push(one)
    else groups.set(key, [one])
  }
  return [...groups.values()]
}

/** A run a test was seen in, with one result for all its attempts and reports: `flaky` when it both failed and passed there. */
export type FlakyRun = {
  id: number
  attempt: number
  workflow: string
  project: string
  at: string
  outcome: Outcome
}

const outcomeOf = (seen: readonly Observation[]): Outcome => {
  const passed = seen.some((o) => o.status === 'passed')
  if (seen.some(isFailure)) return passed ? 'flaky' : 'failed'
  return passed ? 'passed' : 'skipped'
}

/** The runs of the observations, in the order they come, each once however many attempts or reports it left. */
export const runsOf = (obs: readonly Observation[]): FlakyRun[] =>
  grouped(obs, (o) => `${o.run_id} ${o.project ?? ''}`).flatMap((seen) => {
    const [newest] = seen
    return newest
      ? [
          {
            id: newest.run_id,
            attempt: Math.max(...seen.map((o) => o.attempt || 1)),
            workflow: newest.workflow,
            project: newest.project ?? '',
            at: newest.at,
            outcome: outcomeOf(seen),
          },
        ]
      : []
  })

const barOf: Record<Outcome, { value: number; tone: Tone; words: string }> = {
  failed: { value: 2, tone: 'danger', words: 'failed' },
  flaky: { value: 2, tone: 'warn', words: 'failed, then passed' },
  passed: { value: 1, tone: 'ok', words: 'passed' },
  skipped: { value: 1, tone: 'neutral', words: 'skipped' },
  not_run: { value: 1, tone: 'neutral', words: 'not run' },
}

/** Sparkline bars of the runs, oldest first: a run that failed is tall, one that only passed is short. */
export const historyPoints = (runs: readonly FlakyRun[], max = 40): SparkPoint[] =>
  runs
    .slice(0, max)
    .toReversed()
    .map((run) => {
      const { value, tone, words } = barOf[run.outcome]
      return { value, tone, label: `run ${runIdLabel(run.id)}: ${words}` }
    })

export type Impact = { failed: number; total: number }

/** How many of the runs ended with the test failed, out of all the runs it was seen in. */
export const impactOf = (runs: readonly FlakyRun[]): Impact => ({
  failed: runs.filter((run) => run.outcome === 'failed').length,
  total: runs.length,
})

export type FlakyCommit = { sha: string; branch: string; flip: boolean; both: boolean; runs: FlakyRun[] }

/** The observations by commit, in the order they come: a commit that both failed and passed is what makes a test flaky. Without a sha, a run stands alone. */
export const commitsOf = (obs: readonly Observation[]): FlakyCommit[] =>
  grouped(obs, (o) => o.sha || `run ${o.run_id}`).map((seen) => ({
    sha: seen[0]?.sha ?? '',
    branch: seen[0]?.branch ?? '',
    flip: seen.some((o) => o.flip),
    both: outcomeOf(seen) === 'flaky',
    runs: runsOf(seen),
  }))

/** One row per test and browser project: the same test under two projects is two rows. */
export const testKey = (t: Pick<FlakyTest, 'repo' | 'suite' | 'name' | 'project'>): string =>
  `${t.repo}\u0000${t.suite}\u0000${t.name}\u0000${t.project ?? ''}`

/** The observations of the browser project a row is about, or every one when the row names no project. */
export const observationsOf = (
  test: Pick<FlakyTest, 'project'>,
  obs: readonly Observation[],
): Observation[] => obs.filter((o) => !test.project || o.project === test.project)

export type FlakyShares = { bands: ShareDatum[]; states: ShareDatum[] }

/** Flaky tests split by flip-rate band (half the commits or more, 20% to 49%, below 20%) and by quarantine state; a test listed twice counts once. */
export const flakyShares = (report: Pick<FlakyReport, 'tests' | 'quarantined'>): FlakyShares => {
  const all = new Map<string, FlakyTest>()
  const held = new Set<string>()
  for (const t of report.tests) {
    all.set(testKey(t), t)
    if (t.quarantined) held.add(testKey(t))
  }
  for (const t of report.quarantined) {
    all.set(testKey(t), all.get(testKey(t)) ?? t)
    held.add(testKey(t))
  }
  const tests = [...all.values()]
  const count = (pick: (t: FlakyTest) => boolean): number => tests.filter(pick).length
  return {
    bands: [
      {
        key: 'frequent',
        label: 'Flips on half the commits or more',
        value: count((t) => t.flip_rate >= 0.5),
        tone: 'danger',
      },
      {
        key: 'recurring',
        label: 'Flips on 20% to 49% of commits',
        value: count((t) => t.flip_rate >= 0.2 && t.flip_rate < 0.5),
        tone: 'warn',
      },
      {
        key: 'occasional',
        label: 'Flips on under 20% of commits',
        value: count((t) => t.flip_rate < 0.2),
        tone: 'neutral',
      },
    ],
    states: [
      { key: 'active', label: 'Active', value: tests.length - held.size, tone: 'warn' },
      { key: 'quarantined', label: 'Quarantined', value: held.size, tone: 'info' },
    ],
  }
}
