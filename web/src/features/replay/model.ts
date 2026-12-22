import type { Frame, Replay, Request, Spot, Step } from './types'

const DOES: ReadonlySet<Step['kind']> = new Set(['action', 'assert'])

/** The steps that do or check something, by number; a recording of groups and hooks alone gives all of them. */
export const actsOf = (steps: readonly Step[]): number[] => {
  const acts = steps.flatMap((s, i) => (DOES.has(s.kind) ? [i + 1] : []))
  return acts.length > 0 ? acts : steps.map((_, i) => i + 1)
}

/** The step an address opens: the one it names, else the one that failed, else the last. */
export const openingStep = ({ steps, failed }: Pick<Replay, 'steps' | 'failed'>, asked: number): number => {
  if (asked >= 1 && asked <= steps.length) return asked
  if (failed >= 1 && failed <= steps.length) return failed
  return actsOf(steps).at(-1) ?? 0
}

/** The nearest act after `from`, or before it when `by` is -1; it stays at the first and at the last one. */
export const stepBy = (acts: readonly number[], from: number, by: 1 | -1): number =>
  (by === 1 ? acts.find((n) => n > from) : acts.findLast((n) => n < from)) ?? from

/** The act that ran at a moment: the last one that had begun. */
export const actAt = (steps: readonly Step[], acts: readonly number[], ms: number): number =>
  acts.findLast((n) => (steps[n - 1]?.start_ms ?? 0) <= ms) ?? acts[0] ?? 0

/** The place in the replay of a moment of the time line. */
export const spotAt = (steps: readonly Step[], acts: readonly number[], ms: number): Spot => {
  const step = actAt(steps, acts, ms)
  return { step, before: ms < (steps[step - 1]?.end_ms ?? 0) }
}

/** The moment a place stands for: the start of its step, or the end. */
export const momentOf = (steps: readonly Step[], { step, before }: Spot): number => {
  const s = steps[step - 1]
  return s ? (before ? s.start_ms : s.end_ms) : 0
}

/** The number of the page to show; a step with one page shows it on both sides. */
export const pageAt = (steps: readonly Step[], { step, before }: Spot): number => {
  const s = steps[step - 1]
  if (!s) return 0
  return before ? s.before || s.after : s.after || s.before
}

/** How deep each step lies in its groups. */
export const levelsOf = (steps: readonly Step[]): number[] => {
  const levels: number[] = []
  steps.forEach((s, i) => levels.push(s.parent >= 1 && s.parent <= i ? (levels[s.parent - 1] ?? 0) + 1 : 0))
  return levels
}

/** The picture of the screen at a moment, by number: the last one taken until then, else the first. */
export const frameAt = (frames: readonly Frame[], ms: number): number => {
  let low = 0
  let high = frames.length
  while (low < high) {
    const mid = (low + high) >> 1
    if ((frames[mid]?.at_ms ?? 0) <= ms) low = mid + 1
    else high = mid
  }
  return Math.max(low, Math.min(1, frames.length))
}

/** The pictures of a strip with `slots` places, each at the middle of its share of the time. */
export const stripOf = (frames: readonly Frame[], total: number, slots: number): number[] =>
  frames.length === 0
    ? []
    : Array.from({ length: slots }, (_, i) => frameAt(frames, ((i + 0.5) * total) / slots))

/** True for a request that broke or was refused. */
export const isBad = (r: Pick<Request, 'status' | 'failure'>): boolean => r.failure !== '' || r.status >= 400

const PLAY_LONGEST_MS = 1000
const PLAY_SHORTEST_MS = 120

export type Moment = Spot & { at: number }

/** Every place of a replay in the order of time, as the film shows them. */
export const momentsOf = (steps: readonly Step[], acts: readonly number[]): Moment[] =>
  acts
    .flatMap((step) => {
      const s = steps[step - 1]
      if (!s) return []
      const after = { step, before: false, at: s.end_ms }
      return s.before === 0 || s.before === s.after
        ? [after]
        : [{ step, before: true, at: s.start_ms }, after]
    })
    .toSorted((a, b) => a.at - b.at || a.step - b.step || Number(b.before) - Number(a.before))

/** The place after `from` in the film and how long to wait for it: as long as it took, with long waits cut to a second. */
export const nextMoment = (moments: readonly Moment[], from: Spot): { spot: Spot; wait: number } | null => {
  const at = moments.findIndex((m) => m.step === from.step && m.before === from.before)
  const here = moments[at]
  const next = at === -1 ? moments.find((m) => m.step >= from.step) : moments[at + 1]
  if (!next) return null
  const wait = here ? Math.min(PLAY_LONGEST_MS, Math.max(PLAY_SHORTEST_MS, next.at - here.at)) : 0
  return { spot: { step: next.step, before: next.before }, wait }
}

/** The total of the time line: never zero, and never less than what is drawn on it. */
export const totalOf = (r: Pick<Replay, 'duration_ms' | 'steps' | 'requests'>): number =>
  Math.max(1, r.duration_ms, r.steps.at(-1)?.end_ms ?? 0, r.requests.at(-1)?.at_ms ?? 0)
