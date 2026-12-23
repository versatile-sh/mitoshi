import type { JobView, RunView, StepView } from '../../model/types'
import { chainOf } from './chain'
import { didRun, drift, isFailed, isKept, jobDuration, jobs, queueOf, stepDuration, wallOf } from './derive'

/** `delta` is missing while the second one still runs and has not taken longer yet. */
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

/** `passedOnly` names the attempt a job passed in when it failed in the other one, `flaky` says that no job it needs had failed there, and `keptA` and `keptB` that an attempt did not run it again. */
export type JobDiff = TimingDiff<JobView> & {
  queueA: number | undefined
  queueB: number | undefined
  keptA: boolean
  keptB: boolean
  passedOnly: 'a' | 'b' | null
  flaky: boolean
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

const isOver = (item: JobView | StepView): boolean => item.status === 'completed'

const changeOf = (from: number, to: number, final: boolean): number | undefined => {
  const change = Math.round(to) - Math.round(from)
  return final || change > 0 ? change : undefined
}

const timed = (item: JobView | StepView): boolean =>
  item.status === 'in_progress' || (isOver(item) && item.conclusion !== 'skipped')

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
    const delta =
      a && b && secondsA !== undefined && secondsB !== undefined
        ? changeOf(secondsA, secondsB, isOver(b))
        : undefined
    return { key, name: a?.name ?? b?.name ?? '', a, b, secondsA, secondsB, delta }
  })
}

const passedOnlyIn = (a: JobView | undefined, b: JobView | undefined): JobDiff['passedOnly'] => {
  if (!a || !b) return null
  if (isFailed(a) && b.conclusion === 'success') return 'b'
  return a.conclusion === 'success' && isFailed(b) ? 'a' : null
}

const waitOf = (j: JobView | undefined, d: number): number | undefined =>
  j && j.conclusion !== 'skipped' ? queueOf(j, d) : undefined

const stopped = (j: JobView): boolean => isOver(j) && j.conclusion !== 'success' && j.conclusion !== 'skipped'

const failedByItself = (view: RunView, needs: string[] | undefined): boolean =>
  !view.jobs?.some((j) => stopped(j) && needs?.includes(j.group ?? j.name))

const ranIn = (view: RunView): number => jobs(view).filter((j) => didRun(j) || !isOver(j)).length

const notRunAgain = (j: JobView | undefined): boolean =>
  j !== undefined && isKept(j) && j.conclusion !== 'skipped'

const keptIn = (view: RunView): number => (view.jobs ?? []).filter(notRunAgain).length

/** Compares B against A: the jobs and steps by name and occurrence, how many jobs each attempt ran and kept, how long it took, and how long its longest path waited. */
export const compareRuns = (before: RunView, after: RunView, now: number) => {
  const driftA = drift(before, now)
  const driftB = drift(after, now)
  const rows = compareTimes(before.jobs ?? [], after.jobs ?? [], jobDuration, driftA, driftB).map(
    ({ key, name, a, b, secondsA, secondsB, delta }): JobDiff => {
      const keptA = notRunAgain(a)
      const keptB = notRunAgain(b)
      const kept = keptA || keptB
      const passedOnly = passedOnlyIn(a, b)
      return {
        key,
        name,
        a,
        b,
        secondsA: keptA ? undefined : secondsA,
        secondsB: keptB ? undefined : secondsB,
        delta: kept ? undefined : delta,
        queueA: keptA ? undefined : waitOf(a, driftA),
        queueB: keptB ? undefined : waitOf(b, driftB),
        keptA,
        keptB,
        passedOnly,
        flaky:
          passedOnly !== null && failedByItself(passedOnly === 'b' ? before : after, a?.needs ?? b?.needs),
        steps: kept
          ? []
          : compareTimes(a?.step_views ?? [], b?.step_views ?? [], stepDuration, driftA, driftB),
      }
    },
  )
  return {
    ranA: ranIn(before),
    ranB: ranIn(after),
    keptA: keptIn(before),
    keptB: keptIn(after),
    wallA: wallOf(before, driftA),
    wallB: wallOf(after, driftB),
    waitA: chainOf(before, driftA).wait_s,
    waitB: chainOf(after, driftB).wait_s,
    jobs: rows,
  }
}

export type RunDiff = ReturnType<typeof compareRuns>

const MIN_CHANGE_S = 5
const MIN_CHANGE = 0.1

/** Whether a duration moved by more than two runs of the same code usually differ. */
export const isClear = ({ secondsA, delta }: Pick<JobDiff, 'secondsA' | 'delta'>): boolean =>
  delta !== undefined && Math.abs(delta) >= MIN_CHANGE_S && Math.abs(delta) >= (secondsA ?? 0) * MIN_CHANGE

export type Order = 'change' | 'run'

const weightOf = ({ passedOnly, flaky, delta, keptA, keptB }: JobDiff): number => {
  if (passedOnly) return flaky ? Infinity : Number.MAX_VALUE
  if (keptA || keptB) return -2
  return delta === undefined ? -1 : Math.abs(delta)
}

/** The jobs in the order of the run, or the ones that changed most first: another result, then the time. */
export const orderedJobs = (rows: JobDiff[], order: Order): JobDiff[] =>
  order === 'run'
    ? rows
    : rows.toSorted((x, y) => (weightOf(y) > weightOf(x) ? 1 : weightOf(y) < weightOf(x) ? -1 : 0))
