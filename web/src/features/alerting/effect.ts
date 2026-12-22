import { plural } from '../../lib/format'
import type { Counts } from './types'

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
