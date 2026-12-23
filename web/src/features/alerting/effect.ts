import { plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import type { Counts, DraftEffect, Effect, EffectExample } from './types'

export type EffectSum = { runs: number; judged: number; flagged: number }

/** How many of the runs a detector could judge, and how many of those it flags. */
export const sumOf = (counts: Counts): EffectSum => ({
  runs: counts.length,
  judged: counts.filter((n) => n !== null).length,
  flagged: counts.filter((n) => n !== null && n > 0).length,
})

const share = ({ runs, judged, flagged }: EffectSum): string =>
  judged === runs ? `${flagged} of the last ${plural(runs, 'run')}` : `${flagged} of ${plural(judged, 'run')}`

/** What a detector says about the last runs, in one sentence. */
export const effectText = (counts: Counts | undefined): string => {
  if (!counts || counts.length === 0) return 'No finished run to try it on yet'
  const s = sumOf(counts)
  return s.judged === 0 ? 'The last runs do not hold what it reads' : `Flags ${share(s)}`
}

/** What a draft would say about the last runs beside what is in force, in one sentence. */
export const draftText = (draft: Counts, now: Counts | undefined): string => {
  if (draft.length === 0) return 'No finished run to try it on yet'
  const s = sumOf(draft)
  if (s.judged === 0) return 'The last runs do not hold what it reads'
  const before = now ? sumOf(now).flagged : null
  return `Would flag ${share(s)}${before === null || before === s.flagged ? '' : `, ${before} now`}`
}

/** The runs a detector could not judge, or nothing to say. */
export const unjudgedText = (counts: Counts): string => {
  const s = sumOf(counts)
  const n = s.runs - s.judged
  return n === 0 || s.judged === 0
    ? ''
    : `${plural(n, 'run')} without samples or enough earlier runs ${n === 1 ? 'is' : 'are'} left out`
}

/** What a rule says about the last runs, in force or as a draft, ready to be drawn. */
export type Tried = {
  runs: readonly RunSummary[]
  /** Findings in each of these runs; null where it could not judge the run. */
  counts: Counts
  /** What is in force says, when the counts are the ones of a draft. */
  now?: Counts | undefined
  examples: readonly EffectExample[]
  text: string
  note: string
}

const unread = (effect: Effect | undefined, text: string): Tried => ({
  runs: effect?.runs ?? [],
  counts: (effect?.runs ?? []).map(() => null),
  examples: [],
  text,
  note: '',
})

/** What a rule in force says; `instead` is what to say when there is nothing to try. */
export const triedNow = (effect: Effect | undefined, id: string, instead = ''): Tried => {
  if (!effect) return unread(effect, instead || 'Reading the last runs')
  const counts = effect.detectors[id]
  if (instead || !counts) return unread(effect, instead || effectText(effect.runs.map(() => null)))
  return { runs: effect.runs, counts, examples: [], text: effectText(counts), note: unjudgedText(counts) }
}

/** What a draft would say, with what is still being read. */
export const triedDraft = (data: DraftEffect): Tried => ({
  runs: data.runs,
  counts: data.draft,
  now: data.now,
  examples: data.examples,
  text: draftText(data.draft, data.now),
  note: data.pending > 0 ? `reading ${data.pending} more` : unjudgedText(data.draft),
})

/** A draft that the server cannot try. */
export const triedNothing = (effect: Effect | undefined): Tried =>
  unread(effect, 'No preview while a value cannot be used')

export type FlaggedRun = { run: RunSummary; found: number; place: string }

/** The runs that a rule flags, the newest first, each with the job and the step where it is known. */
export const flaggedRuns = ({ runs, counts, examples }: Tried): FlaggedRun[] =>
  runs.flatMap((run, i) => {
    const found = counts[i] ?? 0
    const at = examples.find((e) => e.run === i)
    return found > 0 ? [{ run, found, place: [at?.job, at?.step].filter(Boolean).join(' / ') }] : []
  })
