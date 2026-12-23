import { asRecord, list, num, numOrNull, str, type Json } from '../../model/read'
import { readReads, readSampled, type Reads, type Sampled } from '../performance/reads'

/** The wait of the jobs created in each hour of the week, Monday first; null where no job was created. */
export type Heat = { jobs: number[][]; p50: (number | null)[][]; p95: (number | null)[][] }

export type CurvePoint = { runners: number; p50: number; p95: number }

/** One runner label: how many of its jobs may run at once, the wait measured and the wait with every other number of runners. `atLeast` says that some runs were not read, so the need may be higher. */
export type Capacity = {
  label: string
  kind: string
  jobs: number
  now: number | null
  source: 'online' | 'seen' | null
  startS: number
  measuredP95: number | null
  replayP95: number | null
  busiest: number
  curve: CurvePoint[]
  atLeast: boolean
}

export type QueuePlan = {
  heat: Heat
  capacity: Capacity[]
  since: string
  runnersReason: string
  coverage: Sampled
  reads: Reads
}

const grid = (v: unknown): (number | null)[][] =>
  Array.isArray(v) ? v.map((row) => (Array.isArray(row) ? row.map(numOrNull) : [])) : []

const capacity = (r: Json): Capacity => {
  const source = str(r.now_source)
  return {
    label: str(r.label),
    kind: str(r.kind),
    jobs: num(r.jobs),
    now: numOrNull(r.now),
    source: source === 'online' || source === 'seen' ? source : null,
    startS: num(r.start_s),
    measuredP95: numOrNull(r.measured_p95_s),
    replayP95: numOrNull(r.replay_p95_s),
    busiest: num(r.busiest_jobs),
    curve: list(r.curve).map((c) => ({
      runners: num(c.runners),
      p50: num(c.wait_p50_s),
      p95: num(c.wait_p95_s),
    })),
    atLeast: r.at_least === true,
  }
}

export const readQueuePlan = (body: unknown): QueuePlan => {
  const r = asRecord(body)
  const heat = asRecord(r.heat)
  return {
    heat: {
      jobs: grid(heat.jobs).map((row) => row.map((v) => v ?? 0)),
      p50: grid(heat.p50_s),
      p95: grid(heat.p95_s),
    },
    capacity: list(r.capacity).map(capacity),
    since: str(r.replayed_since),
    runnersReason: str(asRecord(r.runners).reason),
    coverage: readSampled(r.coverage),
    reads: readReads(r.reads),
  }
}

export const targets = [30, 60, 300, 600] as const

/** A target as people say it: 30s, 1m, 5m. */
export const targetName = (s: number): string => (s < 60 ? `${s}s` : `${s / 60}m`)

/** The target a page starts on: past a minute of waiting people start to notice. */
export const DEFAULT_TARGET = 60

/** The fewest runners that let 95 of 100 jobs start within the target; null when no number of them does, because a runner of this label takes longer than that to start. */
export const needed = (c: Capacity, target: number): number | null =>
  c.curve.find((p) => p.p95 <= target)?.runners ?? null

/** How many machines more than today would keep the target: `none`, a number, or that more of them would not help. */
export const verdictOf = (c: Capacity, target: number): { text: string; tone: 'warn' | 'neutral' } => {
  const need = needed(c, target)
  if (need === null) return { text: 'would not help', tone: 'neutral' }
  if (c.now === null || need <= c.now) return { text: 'none', tone: 'neutral' }
  return { text: `${need - c.now}${c.atLeast ? ' or more' : ''}`, tone: 'warn' }
}

/** True when the plan has a job in any hour of the week. */
export const hasHeat = (h: Heat): boolean => h.jobs.some((row) => row.some((n) => n > 0))

const zoneOffset = (zone: string, at: number): number => {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: zone,
    hourCycle: 'h23',
    year: 'numeric',
    month: 'numeric',
    day: 'numeric',
    hour: 'numeric',
    minute: 'numeric',
  }).formatToParts(at)
  const of = (type: Intl.DateTimeFormatPartTypes): number =>
    Number(parts.find((p) => p.type === type)?.value ?? 0)
  const wall = Date.UTC(of('year'), of('month') - 1, of('day'), of('hour'), of('minute'))
  return Math.round((wall - Math.floor(at / 60_000) * 60_000) / 60_000)
}

/** The offset from UTC, in minutes, of the clock that times are shown in, within what the server takes. */
export const offsetMinutes = (at: number, zone: string): number =>
  Math.max(-840, Math.min(840, zone === 'local' ? -new Date(at).getTimezoneOffset() : zoneOffset(zone, at)))

/** The numbers of runners worth showing: around what is needed and what there is today, at most `limit` of them. */
export const aroundNeed = (c: Capacity, target: number, limit = 10): CurvePoint[] => {
  const need = needed(c, target) ?? c.now ?? c.curve.length
  const from = Math.max(0, Math.min(need, c.now ?? need) - Math.ceil(limit / 3) - 1)
  return c.curve.slice(from, from + limit)
}
