import { signedPct } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import type { Bucket, Summary } from './derive'

export const MIN_FINISHED = 5
export const FLAT_PCT = 2

export type Span = { from: number; to: number }

/** The window of the same length that ends where `current` starts. */
export const previousSpan = (current: Span): Span => ({
  from: current.from - (current.to - current.from),
  to: current.from,
})

export type Verdict = { ok: true } | { ok: false; reason: string }

type Check = {
  current: Summary
  previous: Summary
  previousSpan: Span
  oldestHeld: number | null
}

const day = (ms: number): string => new Date(ms).toISOString().slice(0, 10)

/** Whether a comparison is honest: both periods hold enough finished runs and the previous one is not cut off by what the server keeps. */
export const compareVerdict = ({ current, previous, previousSpan: span, oldestHeld }: Check): Verdict => {
  if (oldestHeld === null)
    return {
      ok: false,
      reason: 'The server holds no run for this repository, so there is nothing to compare.',
    }
  if (oldestHeld >= span.from)
    return {
      ok: false,
      reason: `The server keeps only the newest runs of a repository, back to ${day(oldestHeld)}, so the previous period is not fully covered.`,
    }
  if (current.finished < MIN_FINISHED || previous.finished < MIN_FINISHED)
    return {
      ok: false,
      reason: `Comparison needs at least ${MIN_FINISHED} finished runs in both periods: this one has ${current.finished}, the previous one ${previous.finished}.`,
    }
  return { ok: true }
}

export type Goodness = 'lower' | 'neutral'

export type Move = { text: string; dir: 'up' | 'down' | null; tone: 'ok' | 'warn' | 'neutral' }

/** The change from `before` to `now` as a signed percentage and an arrow; `lower` marks metrics where a drop is good. */
export const moveOf = (now: number | null, before: number | null, good: Goodness): Move | null => {
  if (now === null || before === null) return null
  if (before === 0) return now === 0 ? { text: '±0%', dir: null, tone: 'neutral' } : null
  const pct = (100 * (now - before)) / before
  if (Math.abs(pct) < FLAT_PCT) return { text: '±0%', dir: null, tone: 'neutral' }
  const dir = pct > 0 ? 'up' : 'down'
  const tone = good === 'neutral' ? 'neutral' : pct > 0 ? 'warn' : 'ok'
  return { text: signedPct(pct), dir, tone }
}

/** The previous period's value for each bucket of the current frame, matched by the middle of the bucket shifted back by `shiftMs`. */
export const overlayValues = (
  current: Bucket[],
  previous: Bucket[],
  shiftMs: number,
  pick: (b: Bucket) => number | null,
): (number | null)[] =>
  current.map((b) => {
    const mid = (b.start + b.end) / 2 - shiftMs
    const hit = previous.find((p) => p.start <= mid && mid < p.end)
    return hit ? pick(hit) : null
  })

/** The oldest creation time among the runs, in epoch milliseconds, or null for none. */
export const oldestOf = (runs: RunSummary[]): number | null => {
  const times = runs.map((r) => Date.parse(r.created_at)).filter(Number.isFinite)
  return times.length === 0 ? null : Math.min(...times)
}
