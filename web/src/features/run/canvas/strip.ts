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

/** The colour of one step: how it ended, then what its cache did, then the kind of work. */
export const toneOf = (s: StepView, use: CacheUse | null): Tone => {
  if (s.status === 'in_progress') return 'live'
  if (isFailedConclusion(s.conclusion)) return 'fail'
  if (use) return ofCache[use.result]
  return yours.has(s.kind) ? 'work' : 'idle'
}

const ran = (s: StepView): boolean =>
  s.status === 'in_progress' || (s.status === 'completed' && s.conclusion !== 'skipped')

const loud: ReadonlySet<Tone> = new Set(['fail', 'miss', 'live'])

const offset = (j: JobView, s: StepView): number =>
  j.started_at && s.started_at ? Math.max(0, (Date.parse(s.started_at) - Date.parse(j.started_at)) / 1000) : 0

const factsOf = (caches: RunCaches, id: number): RunCaches => {
  const own = caches.jobs.find((j) => j.jobId === id)
  return { ...caches, jobs: own ? [own] : [] }
}

/** The pieces of one job; steps shorter than `least` fold into one at the end, except a failure, a cache miss and what still runs. */
export const stripOf = (j: JobView, caches: RunCaches | undefined, drift: number, least = 1): Strip => {
  const pieces: Piece[] = []
  const short: StepView[] = []
  const facts = caches && factsOf(caches, j.id)
  for (const s of j.step_views ?? []) {
    if (!ran(s)) continue
    const use = facts ? cacheOfStep(facts, j.id, s.number) : null
    const tone = toneOf(s, use)
    const seconds = stepDuration(s, drift)
    if (seconds < least && !loud.has(tone)) short.push(s)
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

/** The pieces that can be told apart in so many pixels: thin ones join each other, and only a failure, a miss and what runs stay however thin. */
export const drawnPieces = (strip: Strip, room: number): Piece[] => {
  const thin = (p: Piece): boolean => (p.seconds / Math.max(1, strip.total)) * room < LEAST_PX
  const out: Piece[] = []
  let few: Piece | null = null
  for (const p of strip.pieces) {
    if (loud.has(p.tone) || !thin(p)) {
      out.push(p)
      few = null
      continue
    }
    few = few ? joined(few, p) : p
    if (thin(few)) continue
    out.push(few)
    few = null
  }
  return out.length > 0 || !few ? out : [few]
}

const inTime = (j: JobView, p: Piece, drift: number): Piece => {
  if (p.steps.length < 2) return p
  const from = Math.min(...p.steps.map((s) => offset(j, s)))
  const to = Math.max(...p.steps.map((s) => offset(j, s) + stepDuration(s, drift)))
  return { ...p, from, seconds: to - from }
}

/** The pieces of a job at the moments they ran, for so many pixels to a second; steps too thin to see join their neighbours. */
export const timedPieces = (
  j: JobView,
  caches: RunCaches | undefined,
  drift: number,
  px: number,
): Piece[] => {
  const strip = stripOf(j, caches, drift, 0)
  return drawnPieces(strip, strip.total * px).map((p) => inTime(j, p, drift))
}

/** The step a piece stands for, when it is one and not several. */
export const stepOfPiece = (p: Piece | undefined): number | undefined =>
  p?.steps.length === 1 ? p.steps[0]?.number : undefined

/** The words of one piece: the step and its time, what its cache did, or how many short steps it stands for. */
export const pieceText = (p: Piece): { title: string; text: string } => {
  const [only] = p.steps
  if (p.steps.length === 0) return { title: 'No steps reported', text: duration(p.seconds) }
  if (p.steps.length !== 1 || !only)
    return { title: `${p.steps.length} short steps`, text: `${duration(p.seconds)} in total` }
  const used = p.use ? [cacheLook[p.use.result].text, cacheSizeAndTime(p.use)].filter(Boolean).join(', ') : ''
  return {
    title: stepLabel(only.name).text,
    text: [duration(p.seconds), p.tone === 'fail' ? 'failed' : '', used].filter(Boolean).join(' · '),
  }
}

/** The restores of some jobs, counted by what they gave, and the step of the first one that found nothing. */
export type CacheCount = { hit: number; miss: number; first: { job: number; step: number } | null }

export const cacheCount = (caches: RunCaches | undefined, jobIds: readonly number[]): CacheCount => {
  const count: CacheCount = { hit: 0, miss: 0, first: null }
  for (const id of jobIds)
    for (const u of caches?.jobs.find((j) => j.jobId === id)?.uses ?? []) {
      const tone = ofCache[u.result]
      if (tone === 'hit' || tone === 'part') count.hit++
      if (tone !== 'miss') continue
      count.miss++
      count.first ??= { job: id, step: u.step }
    }
  return count
}
