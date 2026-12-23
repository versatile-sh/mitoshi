import type { Tone } from '../../ui'
import type { Outcome } from '../e2e/types'
import type { FlakyTest, Observation } from './types'

/** The flip rate as a whole percent, with a floor of 1 so a rare flip never reads as zero. */
export const flipPct = (rate: number): string => `${rate > 0 ? Math.max(1, Math.round(rate * 100)) : 0}%`

/** The badge tone of a flip rate: half the commits or more is danger, 20% or more is a warning. */
export const flipTone = (rate: number): Tone => (rate >= 0.5 ? 'danger' : rate >= 0.2 ? 'warn' : 'neutral')

const isFailure = (o: Observation): boolean => o.status === 'failed' || o.status === 'error'
const isPass = (o: Observation): boolean => o.status === 'passed'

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

/** A run a test was seen in, with one result for all its attempts and reports: `flaky` when it both failed and passed there, also when only its report tells of the first try. */
export type FlakyRun = {
  id: number
  attempt: number
  number: number
  workflow: string
  project: string
  sha: string
  branch: string
  at: string
  outcome: Outcome
}

const outcomeOf = (seen: readonly Observation[]): Outcome => {
  const passed = seen.some(isPass)
  if (seen.some((o) => isFailure(o) || o.retried === true)) return passed ? 'flaky' : 'failed'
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
            number: newest.run_number,
            workflow: newest.workflow,
            project: newest.project ?? '',
            sha: newest.sha,
            branch: newest.branch,
            at: newest.at,
            outcome: outcomeOf(seen),
          },
        ]
      : []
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
    both: seen.some(isFailure) && seen.some(isPass),
    runs: runsOf(seen),
  }))

/** The name of a row in the address: a test under two browser projects is two rows. */
export const testKey = (t: Pick<FlakyTest, 'repo' | 'suite' | 'name' | 'project'>): string =>
  [t.repo, t.suite, t.project ?? '', t.name].filter(Boolean).join(' ')

/** The observations of the browser project a row is about, or every one when the row names no project. */
export const observationsOf = (
  test: Pick<FlakyTest, 'project'>,
  obs: readonly Observation[],
): Observation[] => obs.filter((o) => !test.project || o.project === test.project)
