import { duration } from '../../lib/format'
import type { Conclusion, JobView, RunView, Status, StepKind } from '../../model/types'
import { didRun, isWaiting, jobDuration, jobs, queueOf, shareOfRun, stepDuration, type Lane } from './derive'

export const TICK_STEPS = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400]

export const tickStep = (span: number, max = 8): number =>
  TICK_STEPS.find((s) => span / s <= max) ?? TICK_STEPS[TICK_STEPS.length - 1] ?? 14400

export const ticks = (span: number): number[] => {
  const step = tickStep(span)
  return Array.from({ length: Math.floor(span / step) + 1 }, (_, i) => i * step)
}

export type RowKind = 'ran' | 'waiting' | 'skipped' | 'cancelled' | 'idle'

export type StepBar = {
  number: number
  name: string
  kind: StepKind
  status: Status
  conclusion: Conclusion
  from: number
  to: number
}

export type JobRow = {
  job: JobView
  kind: RowKind
  critical: boolean
  queue_s: number
  queueFrom: number
  queueTo: number
  runFrom: number
  runTo: number
  etaTo: number
  steps: StepBar[]
}

export type Chart = {
  rows: ReadonlyMap<number, JobRow>
  span: number
  ticks: number[]
  now: number | null
  critical: boolean
  origin: number
}

const ms = (iso: string | null | undefined): number | null => {
  if (!iso) return null
  const t = Date.parse(iso)
  return Number.isFinite(t) ? t : null
}

const kindOf = (j: JobView): RowKind => {
  if (j.conclusion === 'skipped') return 'skipped'
  if (didRun(j)) return 'ran'
  if (j.conclusion === 'cancelled') return 'cancelled'
  return isWaiting(j) ? 'waiting' : 'idle'
}

const stepBars = (job: JobView, from: number, d: number, rel: (t: number) => number): StepBar[] => {
  const out: StepBar[] = []
  let cursor = from
  for (const s of job.step_views ?? []) {
    const dur = stepDuration(s, d)
    if (dur <= 0 && s.status !== 'in_progress') continue
    const started = ms(s.started_at)
    const start = started === null ? cursor : rel(started)
    const end = start + dur
    out.push({
      number: s.number,
      name: s.name,
      kind: s.kind,
      status: s.status,
      conclusion: s.conclusion ?? '',
      from: start,
      to: end,
    })
    cursor = end
  }
  return out
}

/** The jobs of a run on one time axis, `d` seconds after it was reported; the rows of jobs that ended come from `before`, an earlier chart of the same report. */
export const buildChart = (view: RunView, d: number, withQueue: boolean, before?: Chart): Chart => {
  const now = (ms(view.at) ?? 0) + d * 1000
  const running = jobs(view).some((j) => j.status !== 'completed')
  const raw = jobs(view).map((job) => {
    const kind = kindOf(job)
    const created = ms(job.created_at) ?? now
    const started = ms(job.started_at)
    const runFrom = started ?? created
    const runTo = kind === 'ran' ? runFrom + jobDuration(job, d) * 1000 : runFrom
    const eta =
      kind === 'ran' && job.status === 'in_progress' ? Math.max(0, (job.progress?.eta_s ?? 0) - d) : 0
    return {
      job,
      kind,
      created,
      runFrom,
      runTo,
      etaTo: runTo + eta * 1000,
      queueTo: started ?? (kind === 'waiting' ? now : created),
    }
  })
  const ran = raw.filter((r) => r.kind === 'ran')
  const waiting = raw.filter((r) => r.kind === 'waiting')
  const drawn = withQueue ? [...ran, ...waiting] : ran
  const starts = withQueue ? drawn.map((r) => r.created) : ran.map((r) => r.runFrom)
  const origin = Math.min(...(starts.length ? starts : waiting.map((r) => r.created)), now)
  const ends = [
    ...ran.map((r) => r.etaTo),
    ...(withQueue ? waiting.map((r) => r.queueTo) : []),
    ...(running ? [now] : []),
  ]
  const end = Math.max(origin + 1000, ...ends)
  const rel = (t: number) => (t - origin) / 1000
  const rows = new Map<number, JobRow>()
  const known = before?.origin === origin ? before.rows : undefined
  for (const r of raw) {
    const ended = r.job.status === 'completed' ? known?.get(r.job.id) : undefined
    rows.set(
      r.job.id,
      ended ?? {
        job: r.job,
        kind: r.kind,
        critical: r.job.critical,
        queue_s: queueOf(r.job, d),
        queueFrom: rel(r.created),
        queueTo: rel(r.queueTo),
        runFrom: rel(r.runFrom),
        runTo: rel(r.runTo),
        etaTo: rel(r.etaTo),
        steps: r.kind === 'ran' ? stepBars(r.job, rel(r.runFrom), d, rel) : [],
      },
    )
  }
  const span = rel(end)
  return {
    rows,
    span,
    ticks: ticks(span),
    now: running ? rel(now) : null,
    critical: raw.some((r) => r.job.critical),
    origin,
  }
}

const startOf = (row: JobRow): number => (row.kind === 'ran' ? row.runFrom : Number.POSITIVE_INFINITY)

/** Lanes ordered by when their first job starts, so the chart reads top to bottom in time; jobs that never started come last and ties keep the workflow order. */
export const orderedLanes = (chart: Chart, lanes: readonly Lane[]): Lane[] => {
  const first = (lane: Lane): number =>
    Math.min(
      ...lane.jobs.flatMap((j) => {
        const row = chart.rows.get(j.id)
        return row ? [startOf(row)] : []
      }),
    )
  return lanes.toSorted((a, b) => {
    const x = first(a)
    const y = first(b)
    return x === y ? 0 : x < y ? -1 : 1
  })
}

export type Span = { from: number; to: number; etaTo: number; critical: boolean }

/** The stretch of time a matrix group covers, from its first shard start to its last end; null when no shard ran. */
export const groupSpan = (chart: Chart, lane: Lane): Span | null => {
  const ran = lane.jobs.flatMap((j) => {
    const row = chart.rows.get(j.id)
    return row && row.kind === 'ran' ? [row] : []
  })
  if (ran.length === 0) return null
  return {
    from: Math.min(...ran.map((r) => r.runFrom)),
    to: Math.max(...ran.map((r) => r.runTo)),
    etaTo: Math.max(...ran.map((r) => r.etaTo)),
    critical: ran.some((r) => r.critical),
  }
}

/** The one line a row says on hover or focus: what the job did, how long it waited, its share of the run. Without `d` a job that still runs says no time, for one that counts beside it. */
export const readout = (row: JobRow, d: number | null, wall: number): string => {
  switch (row.kind) {
    case 'skipped':
      return 'skipped'
    case 'cancelled':
      return 'cancelled before it started'
    case 'idle':
      return 'did not start'
    case 'waiting':
      return `waiting ${duration(row.queue_s)} for a runner`
    default: {
      const share = shareOfRun(row.job, wall, d ?? 0)
      const counts = d === null && row.job.status === 'in_progress'
      return [
        counts ? '' : `ran ${duration(jobDuration(row.job, d ?? 0))}`,
        row.queue_s > 0 ? `waited ${duration(row.queue_s)}` : '',
        share > 0 ? `${Math.round(share)}% of run` : '',
      ]
        .filter(Boolean)
        .join(' · ')
    }
  }
}
