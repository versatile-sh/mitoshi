import type { JobView, RunView } from '../../model/types'
import { didRun, isWaiting, jobDuration, jobs, queueOf } from './derive'

export const TICK_STEPS = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400]

export const tickStep = (span: number, max = 8): number =>
  TICK_STEPS.find((s) => span / s <= max) ?? TICK_STEPS[TICK_STEPS.length - 1] ?? 14400

export const ticks = (span: number): number[] => {
  const step = tickStep(span)
  return Array.from({ length: Math.floor(span / step) + 1 }, (_, i) => i * step)
}

export const tickLabel = (s: number): string => {
  if (s < 60) return `${s}s`
  if (s < 3600) {
    const m = Math.floor(s / 60)
    return s % 60 === 0 ? `${m}m` : `${m}m ${s % 60}s`
  }
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return m === 0 ? `${h}h` : `${h}h ${m}m`
}

export type RowKind = 'ran' | 'waiting' | 'skipped' | 'cancelled' | 'idle'

export type JobRow = {
  job: JobView
  kind: RowKind
  queue_s: number
  queueFrom: number
  queueTo: number
  runFrom: number
  runTo: number
  etaTo: number
}

export type Chart = {
  rows: ReadonlyMap<number, JobRow>
  span: number
  ticks: number[]
  now: number | null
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

export const buildChart = (view: RunView, d: number, withQueue: boolean): Chart => {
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
  for (const r of raw)
    rows.set(r.job.id, {
      job: r.job,
      kind: r.kind,
      queue_s: queueOf(r.job, d),
      queueFrom: rel(r.created),
      queueTo: rel(r.queueTo),
      runFrom: rel(r.runFrom),
      runTo: rel(r.runTo),
      etaTo: rel(r.etaTo),
    })
  const span = rel(end)
  return { rows, span, ticks: ticks(span), now: running ? rel(now) : null }
}
