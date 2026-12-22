import { isFailedConclusion } from '../../model/conclusion'
import type { LogSection } from './types'

/** Which steps of a log start open: the ones with a failure or a note, else the first that failed, else the only one. */
export const openByDefault = (sections: readonly LogSection[], flagged: ReadonlySet<number>): boolean[] => {
  if (flagged.size > 0) return sections.map((s) => flagged.has(s.index))
  const failed = sections.find((s) => s.step !== undefined && isFailedConclusion(s.step.conclusion))
  return sections.map((s) => s === failed || sections.length === 1)
}
