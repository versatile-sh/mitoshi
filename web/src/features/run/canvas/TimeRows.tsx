import { useLayoutEffect, type ReactNode } from 'react'
import { useExternalStore } from '../../../lib/externalStore'
import type { Entry } from '../timeline'
import { rowsToDraw } from './heldRows'
import type { TimeStage } from './timeStage'

export type TimeRowsProps = {
  stage: Pick<TimeStage, 'held' | 'dress'>
  entries: readonly Entry[]
  /** The keys of the rows that stay in the list wherever the reader looks. */
  always: readonly (string | null)[]
  children: (entry: Entry, at: number) => ReactNode
}

/** The rows of a timeline as a list: all of a usual run, and of a large one those that are in sight and have something to say. */
export const TimeRows = ({ stage, entries, always, children }: TimeRowsProps) => {
  const held = useExternalStore(stage.held)
  const kept = always.map((key) => entries.findIndex((e) => e.key === key))
  useLayoutEffect(function dressTheRows() {
    stage.dress()
  })
  return (
    <ul className="tl-names" data-names aria-label="Jobs on a shared time axis">
      {rowsToDraw(entries.length, held, kept).map((at) => {
        const entry = entries[at]
        return entry ? children(entry, at) : null
      })}
    </ul>
  )
}
