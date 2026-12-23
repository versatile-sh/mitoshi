import { runIdLabel } from '../../lib/runName'
import type { ShareDatum, SparkPoint, Tone } from '../../ui'
import type { FlakyReport, FlakyTest, Observation } from './types'

/** The flip rate as a whole percent, with a floor of 1 so a rare flip never reads as zero. */
export const flipPct = (rate: number): string => `${rate > 0 ? Math.max(1, Math.round(rate * 100)) : 0}%`

/** The badge tone of a flip rate: half the commits or more is danger, 20% or more is a warning. */
export const flipTone = (rate: number): Tone => (rate >= 0.5 ? 'danger' : rate >= 0.2 ? 'warn' : 'neutral')

const isFailure = (o: Observation): boolean => o.status === 'failed' || o.status === 'error'

/** Sparkline bars of the observations, oldest first: failures tall and red, passes short and green. */
export const historyPoints = (obs: readonly Observation[], max = 40): SparkPoint[] =>
  obs
    .slice(0, max)
    .toReversed()
    .map((o) => {
      const failed = isFailure(o)
      return {
        value: failed ? 2 : 1,
        tone: failed ? 'danger' : o.status === 'passed' ? 'ok' : 'neutral',
        label: `run ${runIdLabel(o.run_id)}: ${o.status}${o.flip ? ' (flipped on its commit)' : ''}`,
      }
    })

export type Impact = { failed: number; total: number }

/** How many of the observed runs failed or errored, out of all the runs the test was seen in. */
export const impactOf = (obs: readonly Observation[]): Impact => ({
  failed: obs.filter(isFailure).length,
  total: obs.length,
})

export type FlakyCommit = { sha: string; branch: string; flip: boolean; both: boolean; runs: Observation[] }

/** The observations by commit, in the order they come: a commit that both failed and passed is what makes a test flaky. Without a sha, a run stands alone. */
export const commitsOf = (obs: readonly Observation[]): FlakyCommit[] => {
  const groups = new Map<string, Observation[]>()
  for (const o of obs) {
    const key = o.sha || `run ${o.run_id}`
    const runs = groups.get(key)
    if (runs) runs.push(o)
    else groups.set(key, [o])
  }
  return [...groups.values()].map((runs) => ({
    sha: runs[0]?.sha ?? '',
    branch: runs[0]?.branch ?? '',
    flip: runs.some((o) => o.flip),
    both: runs.some(isFailure) && runs.some((o) => o.status === 'passed'),
    runs,
  }))
}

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
