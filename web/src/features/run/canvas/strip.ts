import { duration } from '../../../lib/format'
import { isFailedConclusion } from '../../../model/conclusion'
import { stepLabel } from '../../../model/read'
import type { JobView, StepKind, StepView } from '../../../model/types'
import {
  cacheLook,
  cacheOfStep,
  cacheSizeAndTime,
  type CacheResult,
  type CacheUse,
  type JobCaches,
  type RunCaches,
} from '../../performance/cacheUses'
import { didRun, isFailed, jobDuration, stepDuration } from '../derive'

/** What a piece of time was spent on; the only thing the colours of the canvas and of the timeline say. */
export type Tone = 'work' | 'idle' | 'hit' | 'part' | 'miss' | 'fail' | 'live'

export type Piece = {
  key: number
  tone: Tone
  seconds: number
  from: number
  steps: StepView[]
  use: CacheUse | null
}

/** The steps of a job as pieces of time, the seconds still expected, and how long the whole is. */
export type Strip = { pieces: Piece[]; left: number; total: number }

const yours: ReadonlySet<StepKind> = new Set(['build', 'test', 'lint', 'other'])

const ofCache: Record<CacheResult, Tone> = {
  exact: 'hit',
  restored: 'hit',
  partial: 'part',
  missed: 'miss',
  not_restored: 'miss',
  saved: 'idle',
  kept: 'idle',
  not_saved: 'idle',
}

/** The step a job failed in, the first of several. */
export const failedStep = (j: JobView): StepView | undefined =>
  isFailed(j) ? (j.step_views ?? []).find((s) => isFailedConclusion(s.conclusion)) : undefined

/** The colour of one step: how it ended, then what its cache did, then the kind of work. */
export const toneOf = (s: StepView, use: CacheUse | null): Tone => {
  if (s.status === 'in_progress') return 'live'
  if (isFailedConclusion(s.conclusion)) return 'fail'
  if (use) return ofCache[use.result]
  return yours.has(s.kind) ? 'work' : 'idle'
}

const ran = (s: StepView): boolean =>
  s.status === 'in_progress' || (s.status === 'completed' && s.conclusion !== 'skipped')

const alone: ReadonlySet<Tone> = new Set(['fail', 'miss', 'live', 'hit', 'part'])

const offset = (j: JobView, s: StepView): number =>
  j.started_at && s.started_at ? Math.max(0, (Date.parse(s.started_at) - Date.parse(j.started_at)) / 1000) : 0

const byJob = new WeakMap<RunCaches, ReadonlyMap<number, JobCaches>>()

/** What the caches of a run did for one job, without a search through all of its jobs. */
export const cachesOfJob = (caches: RunCaches, id: number): JobCaches | undefined => {
  const known = byJob.get(caches) ?? new Map(caches.jobs.map((j) => [j.jobId, j] as const))
  byJob.set(caches, known)
  return known.get(id)
}

const factsOf = (caches: RunCaches, id: number): RunCaches => {
  const own = cachesOfJob(caches, id)
  return { ...caches, jobs: own ? [own] : [] }
}

/** The pieces of one job; steps shorter than `least` fold into one at the end, except a failure, what a cache gave and what still runs. */
export const stripOf = (j: JobView, caches: RunCaches | undefined, drift: number, least = 1): Strip => {
  const pieces: Piece[] = []
  const short: StepView[] = []
  const facts = caches && factsOf(caches, j.id)
  for (const s of j.step_views ?? []) {
    if (!ran(s)) continue
    const use = facts ? cacheOfStep(facts, j.id, s.number) : null
    const tone = toneOf(s, use)
    const seconds = stepDuration(s, drift)
    if (seconds < least && !alone.has(tone)) short.push(s)
    else pieces.push({ key: s.number, tone, seconds, from: offset(j, s), steps: [s], use })
  }
  const [first] = short
  if (first)
    pieces.push({
      key: first.number,
      tone: 'idle',
      seconds: short.reduce((n, s) => n + stepDuration(s, drift), 0),
      from: offset(j, first),
      steps: short,
      use: null,
    })
  const spent = jobDuration(j, drift)
  const left = j.status === 'in_progress' ? Math.max(0, (j.progress?.eta_s ?? 0) - drift) : 0
  if (pieces.length === 0 && didRun(j))
    pieces.push({
      key: 0,
      tone: j.status === 'in_progress' ? 'live' : isFailed(j) ? 'fail' : 'work',
      seconds: spent,
      from: 0,
      steps: [],
      use: null,
    })
  return { pieces, left, total: spent + left }
}

const LEAST_PX = 2.5

const joined = (a: Piece, b: Piece): Piece => ({
  ...(b.seconds > a.seconds ? b : a),
  from: Math.min(a.from, b.from),
  seconds: a.seconds + b.seconds,
  steps: [...a.steps, ...b.steps],
  use: null,
})

const joinedInTime = (a: Piece, b: Piece): Piece => {
  const from = Math.min(a.from, b.from)
  const to = Math.max(a.from + a.seconds, b.from + b.seconds)
  return { ...joined(a, b), from, seconds: to - from }
}

/** The pieces that can be told apart in so many pixels: thin ones join each other, and only a failure, what a cache gave and what runs stay however thin. */
export const drawnPieces = (strip: Strip, room: number, join = joined): Piece[] => {
  const thin = (p: Piece): boolean => (p.seconds / Math.max(1, strip.total)) * room < LEAST_PX
  const out: Piece[] = []
  let few: Piece | null = null
  for (const p of strip.pieces) {
    if (alone.has(p.tone) || !thin(p)) {
      out.push(p)
      few = null
      continue
    }
    few = few ? join(few, p) : p
    if (thin(few)) continue
    out.push(few)
    few = null
  }
  return out.length > 0 || !few ? out : [few]
}

/** The pieces of a job at the moments they ran, for so many pixels to a second; steps too thin to see join their neighbours and cover the time from the first to the last. */
export const timedPieces = (strip: Strip, px: number): Piece[] =>
  drawnPieces(strip, strip.total * px, joinedInTime)

/** The step a piece stands for, when it is one and not several. */
export const stepOfPiece = (p: Piece | undefined): number | undefined =>
  p?.steps.length === 1 ? p.steps[0]?.number : undefined

const wholeName = (name: string): string => {
  const { text, full } = stepLabel(name)
  return text.endsWith('…') ? full : text
}

/** The words of one piece: the step and its time, what its cache did, or how many short steps it stands for. */
export const pieceText = (p: Piece): { title: string; text: string } => {
  const [only] = p.steps
  if (p.steps.length === 0) return { title: 'No steps reported', text: duration(p.seconds) }
  if (p.steps.length !== 1 || !only)
    return { title: `${p.steps.length} short steps`, text: `${duration(p.seconds)} in total` }
  const used = p.use ? [cacheLook[p.use.result].text, cacheSizeAndTime(p.use)].filter(Boolean).join(', ') : ''
  return {
    title: wholeName(only.name),
    text: [duration(p.seconds), p.tone === 'fail' ? 'failed' : '', used].filter(Boolean).join(' · '),
  }
}

type StepAt = { job: number; step: number }

/** The restores of some jobs, counted by what they gave, with the step of the first that found nothing and of the first that found its cache. */
export type CacheCount = { hit: number; miss: number; first: StepAt | null; firstHit: StepAt | null }

export const cacheCount = (caches: RunCaches | undefined, jobIds: readonly number[]): CacheCount => {
  const count: CacheCount = { hit: 0, miss: 0, first: null, firstHit: null }
  if (!caches) return count
  for (const id of jobIds)
    for (const u of cachesOfJob(caches, id)?.uses ?? []) {
      const tone = ofCache[u.result]
      if (tone === 'hit' || tone === 'part') {
        count.hit++
        count.firstHit ??= { job: id, step: u.step }
      }
      if (tone !== 'miss') continue
      count.miss++
      count.first ??= { job: id, step: u.step }
    }
  return count
}
