import { wordsOf, type Problem } from '../../lib/problem'
import type { SaveBarProps } from './SaveBar'

/** True when a save was refused because somebody else saved the same thing after this page read it. */
export const isStale = (problem: Problem | null): boolean =>
  problem?.status === 409 && /changed (since|by someone else)/i.test(problem.detail)

/** What a refused save of single values says. The server puts the next one on top of what the other person saved. */
export const refusal = (problem: Problem): string =>
  isStale(problem)
    ? 'Somebody else changed the settings at the same moment, so nothing was saved. Try again.'
    : wordsOf(problem)

/** What the bar of a section that is saved as a whole says after a refused save. When somebody else saved meanwhile, the one way on is to load theirs. */
export const refusedBar = (
  problem: Problem | null,
  { drop, reload }: { drop: () => void; reload: () => void },
): Pick<SaveBarProps, 'problem' | 'labels' | 'disabled' | 'onDiscard'> =>
  isStale(problem)
    ? {
        problem: 'Somebody else saved this meanwhile. Load theirs, then make your change again.',
        labels: { save: 'Save', drop: 'Load theirs' },
        disabled: true,
        onDiscard: reload,
      }
    : { problem: problem ? wordsOf(problem) : '', onDiscard: drop }
