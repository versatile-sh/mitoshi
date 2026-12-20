import type { JobView, RunView, StepView } from '../../model/types'
import { drift, isFailed, jobDuration, jobs, queueOf, stepDuration, wallOf } from './derive'

type TimingDiff<T> = {
  key: string
  name: string
  a: T | undefined
  b: T | undefined
  secondsA: number | undefined
  secondsB: number | undefined
  delta: number | undefined
}

export type StepDiff = TimingDiff<StepView>

export type JobDiff = TimingDiff<JobView> & {
  queueA: number | undefined
  queueB: number | undefined
  steps: StepDiff[]
}

const byOccurrence = <T extends { name: string }>(items: T[]): Map<string, T> => {
  const counts = new Map<string, number>()
  const index = new Map<string, T>()
  for (const item of items) {
    const n = (counts.get(item.name) ?? 0) + 1
    counts.set(item.name, n)
    index.set(`${n}:${item.name}`, item)
  }
  return index
}

const timed = (item: JobView | StepView): boolean =>
  item.status === 'in_progress' || (item.status === 'completed' && item.conclusion !== 'skipped')

const compareTimes = <T extends JobView | StepView>(
  before: T[],
  after: T[],
  measure: (item: T, drift: number) => number,
  driftA: number,
  driftB: number,
): TimingDiff<T>[] => {
  const left = byOccurrence(before)
  const right = byOccurrence(after)
  const keys = new Set([...left.keys(), ...right.keys()])
  return Array.from(keys, (key) => {
    const a = left.get(key)
    const b = right.get(key)
    const secondsA = a && timed(a) ? measure(a, driftA) : undefined
    const secondsB = b && timed(b) ? measure(b, driftB) : undefined
    const delta = secondsA !== undefined && secondsB !== undefined ? secondsB - secondsA : undefined
    return { key, name: a?.name ?? b?.name ?? '', a, b, secondsA, secondsB, delta }
  })
}

/** Compares B against A by name and occurrence, counting only finished pairs in the summary. */
export const compareRuns = (before: RunView, after: RunView, now: number) => {
  const driftA = drift(before, now)
  const driftB = drift(after, now)
  const rows: JobDiff[] = []
  const counts = { faster: 0, slower: 0, fixed: 0, broken: 0 }
  for (const row of compareTimes(jobs(before), jobs(after), jobDuration, driftA, driftB)) {
    const { a, b, delta } = row
    rows.push({
      ...row,
      queueA: a && queueOf(a, driftA),
      queueB: b && queueOf(b, driftB),
      steps: compareTimes(a?.step_views ?? [], b?.step_views ?? [], stepDuration, driftA, driftB),
    })
    if (a?.status !== 'completed' || b?.status !== 'completed') continue
    if (isFailed(a) && b.conclusion === 'success') counts.fixed++
    if (a.conclusion === 'success' && isFailed(b)) counts.broken++
    if (delta === undefined || a.conclusion === 'cancelled' || b.conclusion === 'cancelled') continue
    if (delta < 0) counts.faster++
    if (delta > 0) counts.slower++
  }
  return { wallA: wallOf(before, driftA), wallB: wallOf(after, driftB), jobs: rows, ...counts }
}

export type Order = 'run' | 'slower' | 'faster'

/** Keeps jobs without a duration pair last in either direction. */
export const orderedJobs = (rows: JobDiff[], order: Order): JobDiff[] =>
  order === 'run'
    ? rows
    : rows.toSorted((x, y) => {
        if (x.delta === undefined) return y.delta === undefined ? 0 : 1
        if (y.delta === undefined) return -1
        return order === 'slower' ? y.delta - x.delta : x.delta - y.delta
      })
