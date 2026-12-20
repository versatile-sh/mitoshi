import { isFailedConclusion } from '../../model/conclusion'
import type { StepView } from '../../model/types'
import type { LogSection } from './types'

const OPEN_ALL_LINES = 2000

/** The step a log section belongs to: by title, else by position when both lists have the same length. */
export const stepOfSection = (
  section: LogSection,
  sections: readonly LogSection[],
  steps: readonly StepView[],
): StepView | undefined =>
  steps.find((s) => s.name === section.title) ??
  (sections.length === steps.length ? steps[section.index] : undefined)

export type OpenInput = {
  sections: readonly LogSection[]
  steps: readonly StepView[]
  flagged: ReadonlySet<number>
  lineCount: number
}

/**
 * Which log sections start open: those that hold a failing line or a note, else the first step that failed,
 * else every section while the log is short.
 */
export const openByDefault = ({ sections, steps, flagged, lineCount }: OpenInput): boolean[] => {
  if (flagged.size > 0) return sections.map((s) => flagged.has(s.index))
  const failed = sections.find((s) => {
    const step = stepOfSection(s, sections, steps)
    return step !== undefined && isFailedConclusion(step.conclusion)
  })
  if (failed) return sections.map((s) => s.index === failed.index)
  return sections.map(() => lineCount <= OPEN_ALL_LINES)
}
