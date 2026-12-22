import type { Job } from '../../model/types'
import type { JobTests, LiveTest } from '../livetests/types'
import {
  foundIn,
  momentOf,
  senderOf,
  specsOfJob,
  specsOfReport,
  type Found,
  type LiveSpec,
  type SuiteJob,
} from './liveResults'
import type { MachineReport } from './machines'
import type { E2EReport, Totals } from './types'

/** After this long without a word from its sampler a machine counts as silent: a check run speaks every 30 seconds and is read some time later. */
export const SILENT_MS = 120_000

/** How long after its job ended the report of a machine may still arrive. */
export const GRACE_MS = 120_000

const MAX_SHARDS = 100

export type RunJob = Pick<Job, 'id' | 'name' | 'status' | 'completed_at'>

/** Spec files by what became of them, for the bar of a machine. */
export type SpecCounts = { passed: number; failed: number; not_run: number; running: number; left: number }

/** One machine of a suite: what its job sends live, what its report told, or that nobody heard from it yet. `heard_at` is null without a sampler, `over_at` is when its job ended, and `failed` counts its failed tests and the spec files that failed as a whole. */
export type LiveMachine = {
  key: string
  name: string
  shard: number
  shards: number
  heard_at: number | null
  ended: boolean
  together: boolean
  over: boolean
  over_at: number | null
  reported: boolean
  planned: number | null
  specs: SpecCounts
  carried: number
  running: LiveTest[]
  failed: number
  flaky: number | null
}

/** What is known so far, each result once: `whole` spec files failed without a failed test, `blind` ones ended without a list of tests, and `unsure` machines have a report that cannot tell a flaky test. */
export type LiveTotals = {
  tests: number
  passed: number
  failed: number
  flaky: number
  whole: number
  blind: number
  unsure: number
}

export type LiveView = {
  machines: LiveMachine[]
  specs: LiveSpec[]
  totals: LiveTotals
  hidden: { specs: number; tests: number }
}

export type MachineState =
  | 'running'
  | 'together'
  | 'between'
  | 'silent'
  | 'ended'
  | 'reported'
  | 'unreported'
  | 'lost'
  | 'unheard'

/** The jobs of a run that send the progress of a browser suite. */
export const suitesOf = (jobs: readonly JobTests[]): SuiteJob[] =>
  jobs.filter((j): j is SuiteJob => j.suite !== null)

type Counts = Record<'passed' | 'failed' | 'flaky' | 'skipped' | 'not_run', number>

const sum = (values: readonly number[]): number => values.reduce((a, b) => a + b, 0)

const each = (of: (k: keyof Counts) => number): Counts => ({
  passed: of('passed'),
  failed: of('failed'),
  flaky: of('flaky'),
  skipped: of('skipped'),
  not_run: of('not_run'),
})

const addAll = (all: readonly Counts[]): Counts => each((k) => sum(all.map((c) => c[k])))

const countsOf = (t: Totals): Counts => each((k) => t[k] ?? 0)

/** The part of a job that reports tell: `covers` when they have everything its sampler sent, `flaky` when they can tell a flaky test. */
type Cover = { covers: boolean; reported: boolean; flaky: boolean; counts: Counts }

const coverOf = ({ job_id, suite }: SuiteJob, reports: readonly MachineReport[]): Cover => {
  const parts = reports.flatMap((m) => m.jobs.filter((j) => j.job_id === job_id))
  const specs = sum(parts.map((p) => p.specs))
  const ended = suite.specs + suite.specs_only
  const covers =
    parts.length > 0 &&
    ((suite.carried === 0 && specs >= ended) ||
      (suite.specs_only === 0 && sum(parts.map((p) => p.totals.tests)) >= suite.tests.tests))
  return {
    covers,
    reported: covers || (parts.length > 0 && specs >= ended - suite.carried),
    flaky: parts.some((p) => p.totals.flaky !== null),
    counts: addAll(parts.map((p) => countsOf(p.totals))),
  }
}

const wholeIn = (specs: readonly LiveSpec[]): number => specs.filter((s) => s.whole).length

/** The tests of a job, each result once: what reports tell of it, and what its sampler sent beyond them. A JUnit file counts a flaky test as passed, so there the live count tells them apart. */
const testsOf = ({ suite }: SuiteJob, cover: Cover, specs: readonly LiveSpec[]): Counts => {
  const live = countsOf(suite.tests)
  const told = cover.flaky
    ? cover.counts
    : { ...cover.counts, flaky: live.flaky, passed: Math.max(0, cover.counts.passed - live.flaky) }
  if (cover.covers) return told
  const whole = suite.trouble.filter((t) => t.title.length === 0).length
  return {
    ...each((k) => Math.max(told[k], live[k])),
    failed: Math.max(told.failed, live.failed + whole) - wholeIn(specs),
  }
}

const isTwice = (names: readonly string[], name: string): boolean =>
  names.filter((n) => n === name).length > 1

const namesOf = (suites: readonly SuiteJob[], jobs: readonly RunJob[]): string[] => {
  const plain = suites.map((s) => jobs.find((j) => j.id === s.job_id)?.name ?? `Job ${s.job_id}`)
  const sharded = plain.map((name, i) => {
    const shard = suites[i]?.suite.shard ?? 0
    return shard > 0 && isTwice(plain, name) ? `${name}, shard ${shard}` : name
  })
  return sharded.map((name, i) =>
    isTwice(sharded, name) ? `${name} #${sharded.slice(0, i + 1).filter((n) => n === name).length}` : name,
  )
}

const quiet: Omit<LiveMachine, 'key' | 'name' | 'shard' | 'shards'> = {
  heard_at: null,
  ended: false,
  together: false,
  over: false,
  over_at: null,
  reported: false,
  planned: null,
  specs: { passed: 0, failed: 0, not_run: 0, running: 0, left: 0 },
  carried: 0,
  running: [],
  failed: 0,
  flaky: 0,
}

type Part = { job: SuiteJob; name: string; cover: Cover; tests: Counts; specs: LiveSpec[] }

const machineOf = (
  { job, name, cover, tests, specs }: Part,
  info: RunJob | undefined,
  over: boolean,
): LiveMachine => {
  const { suite } = job
  const done = over || info?.status === 'completed'
  const running = done ? 0 : job.running.length + job.running_more
  return {
    key: String(job.job_id),
    name,
    shard: suite.shard,
    shards: suite.shards,
    heard_at: job.received_at,
    ended: suite.ended,
    together: suite.together,
    over: done,
    over_at: momentOf(info?.completed_at),
    reported: cover.reported,
    planned: job.total || null,
    specs: {
      passed: Math.max(0, job.done - job.failed - suite.not_run),
      failed: job.failed,
      not_run: suite.not_run,
      running,
      left: Math.max(0, job.total - job.done - running),
    },
    carried: suite.carried,
    running: done ? [] : job.running,
    failed: tests.failed + wholeIn(specs),
    flaky: tests.flaky,
  }
}

type Alone = { machine: LiveMachine; report: MachineReport; specs: LiveSpec[] }

const aloneOf = (m: MachineReport, report: Pick<E2EReport, 'runs'>, nth: number): Alone => {
  const key = `${m.framework}|${m.shard}|${m.machine}|${nth}`
  const name = m.machine || (m.shard > 0 ? `Shard ${m.shard}` : 'Uploaded report')
  const specs = specsOfReport(foundIn(m, report), name, key)
  const failed = Math.min(m.specs, specs.filter((s) => s.outcome === 'failed').length)
  return {
    report: m,
    specs,
    machine: {
      ...quiet,
      key,
      name,
      shard: m.shard,
      shards: 0,
      reported: true,
      planned: m.specs,
      specs: { ...quiet.specs, passed: m.specs - failed, failed },
      failed: m.totals.failed,
      flaky: m.totals.flaky,
    },
  }
}

const unheard = (runner: string, shard: number, shards: number): LiveMachine => ({
  ...quiet,
  key: `${runner}|${shard}`,
  name: `Shard ${shard}`,
  shard,
  shards,
})

/** The shards nobody heard from yet, when every job of a runner names the same number of them. */
const unheardOf = (suites: readonly SuiteJob[], reports: readonly MachineReport[]): LiveMachine[] =>
  [...new Set(suites.map((s) => s.runner))].flatMap((runner) => {
    const group = suites.filter((s) => s.runner === runner)
    const shards = group[0]?.suite.shards ?? 0
    if (shards > MAX_SHARDS || group.some((s) => s.suite.shards !== shards)) return []
    const heard = new Set([
      ...group.map((s) => s.suite.shard),
      ...reports.filter((m) => runner === 'spec' || m.framework === runner).map((m) => m.shard),
    ])
    return Array.from({ length: shards }, (_, i) => i + 1)
      .filter((n) => !heard.has(n))
      .map((n) => unheard(runner, n, shards))
  })

const byName = (a: LiveMachine, b: LiveMachine): number =>
  a.name.localeCompare(b.name, 'en', { numeric: true })

const newestFirst = (a: LiveSpec, b: LiveSpec): number => (b.at ?? 0) - (a.at ?? 0)

const partsOf = (
  suites: readonly SuiteJob[],
  jobs: readonly RunJob[],
  report: Pick<E2EReport, 'runs'>,
  reports: readonly MachineReport[],
): Part[] => {
  const names = namesOf(suites, jobs)
  const found = new Map<number | undefined, Found[]>(suites.map((s) => [s.job_id, []]))
  for (const m of reports)
    if (m.jobs.length > 0)
      for (const f of foundIn(m, report)) found.get(senderOf(m, f.test.spec, suites))?.push(f)
  return suites.map((job, i) => {
    const cover = coverOf(job, reports)
    const name = names[i] ?? ''
    const tells = cover.covers ? (['failed', ...(cover.flaky ? ['flaky' as const] : [])] as const) : []
    const specs = specsOfJob(job, name, found.get(job.job_id) ?? [], tells)
    return { job, name, cover, specs, tests: testsOf(job, cover, specs) }
  })
}

/** What a run that goes shows: its machines, the specs that ended, newest first, and the totals so far. The report of a machine takes the place of what its job sent live, so no result counts twice. `attempt` is the attempt on screen, and `over` says that the run ended. */
export const liveView = ({
  suites,
  report,
  jobs,
  attempt,
  over,
}: {
  suites: readonly SuiteJob[]
  report: Pick<E2EReport, 'runs' | 'machines'> | undefined
  jobs: readonly RunJob[]
  attempt: number
  over: boolean
}): LiveView => {
  const reports = report?.machines ?? []
  const runs = { runs: report?.runs ?? [] }
  const parts = partsOf(suites, jobs, runs, reports)
  const alone = reports.filter((m) => m.jobs.length === 0).map((m, i) => aloneOf(m, runs, i))
  const live = parts.map((p) =>
    machineOf(
      p,
      jobs.find((j) => j.id === p.job.job_id),
      over,
    ),
  )
  const specs = [...parts, ...alone].flatMap((p) => p.specs).toSorted(newestFirst)
  const counts = addAll([...parts.map((p) => p.tests), ...alone.map((a) => countsOf(a.report.totals))])
  const ended = sum([
    ...parts.map(({ job }) => job.suite.specs + job.suite.specs_only),
    ...alone.map((a) => a.report.specs),
  ])
  return {
    machines: [
      ...live.toSorted(byName),
      ...alone.map((a) => a.machine).toSorted(byName),
      ...(attempt > 1 ? [] : unheardOf(suites, reports)),
    ],
    specs,
    totals: {
      tests: sum(Object.values(counts)),
      passed: counts.passed,
      failed: counts.failed,
      flaky: counts.flaky,
      whole: wholeIn(specs),
      blind: sum(parts.map((p) => (p.cover.covers ? 0 : p.job.suite.specs_only))),
      unsure: alone.filter((a) => a.report.totals.flaky === null).length,
    },
    hidden: {
      specs: Math.max(0, ended - specs.filter((s) => s.outcome !== 'not_run').length),
      tests: Math.max(0, counts.failed + counts.flaky - sum(specs.map((s) => s.tests.length))),
    },
  }
}

const isLate = (m: LiveMachine, now: number): boolean => m.over && now - (m.over_at ?? 0) > GRACE_MS

const wasSilent = (m: LiveMachine, now: number): boolean =>
  (m.over ? (m.over_at ?? 0) : now) - (m.heard_at ?? 0) > SILENT_MS

/** What a machine is doing, from what it sent, what its report told and how its job stands. */
export const stateOf = (m: LiveMachine, now: number): MachineState => {
  const busy = m.specs.running > 0 && !m.ended
  if (m.reported && !busy) return 'reported'
  if (m.heard_at === null) return 'unheard'
  if (m.ended) return isLate(m, now) ? 'unreported' : 'ended'
  if (wasSilent(m, now)) return 'silent'
  if (m.over) return 'lost'
  if (busy) return 'running'
  return m.together ? 'together' : 'between'
}

/** Whether the report of a job that sent its suite live may still arrive: the suite or the job ended, and it is not here yet. */
export const isDue = (
  job: SuiteJob,
  info: RunJob | undefined,
  reports: readonly MachineReport[],
  now: number,
): boolean => {
  const over = info?.status === 'completed'
  if (!job.suite.ended && !over) return false
  if (over && now - (momentOf(info.completed_at) ?? 0) > GRACE_MS) return false
  return !coverOf(job, reports).reported
}
