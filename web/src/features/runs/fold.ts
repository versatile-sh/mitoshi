import { DEPENDABOT, updateOf } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'

/** One line of a list of runs: a run, or the updates of Dependabot in one repository, which open in place. */
export type RunLine =
  | { kind: 'run'; key: string; run: RunSummary }
  | { kind: 'updates'; key: string; repo: string; runs: RunSummary[] }

/** What tells one run from another in a list. */
export const runKey = (r: RunSummary): string => `${r.repo}/${r.id}/${r.attempt}`

/** The key of a line. */
export const lineKey = (line: RunLine): string => line.key

/** The runs as lines, in their order: the updates of Dependabot in one repository are one line, at the place of the first of them. A single update stays a run. */
export const linesOf = (runs: readonly RunSummary[]): RunLine[] => {
  const updates = new Map<string, RunSummary[]>()
  for (const r of runs)
    if (r.workflow === DEPENDABOT) updates.set(r.repo, [...(updates.get(r.repo) ?? []), r])
  return runs.flatMap((run): RunLine[] => {
    const own = run.workflow === DEPENDABOT ? (updates.get(run.repo) ?? []) : []
    if (own.length < 2) return [{ kind: 'run', key: runKey(run), run }]
    return own[0] === run ? [{ kind: 'updates', key: `updates/${run.repo}`, repo: run.repo, runs: own }] : []
  })
}

/** The package systems of some updates, the one with most of them first, each with its count where it has more than one. */
export const systemsOf = (runs: readonly RunSummary[]): string => {
  const counts = new Map<string, number>()
  for (const r of runs) {
    const system = updateOf(r.title)?.system
    if (system) counts.set(system, (counts.get(system) ?? 0) + 1)
  }
  return [...counts]
    .toSorted((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([system, n]) => (n > 1 ? `${system} ${n}` : system))
    .join(', ')
}
