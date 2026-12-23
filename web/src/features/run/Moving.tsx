import type { ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { pageTime, useNow } from '../../lib/now'
import type { RunView } from '../../model/types'
import { drift } from './derive'

/** Reads the seconds since the report of a run at the moment it is called, for words that are said once, such as a tooltip. A run of the sample data stands still. */
export const useSeconds = (view: RunView): (() => number) => {
  const stands = useConfig().mode === 'demo'
  return () => (stands ? 0 : drift(view, pageTime()))
}

export type MovingProps = { view: RunView | null; pace?: number; children: (drift: number) => ReactNode }

/** The part of a page that moves by itself while a run goes on: drawn again with the seconds since the report, in steps of `pace`, while nothing around it is. Without a run it rests, and a run of the sample data stands still. */
export const Moving = ({ view, pace = 1, children }: MovingProps) => {
  const moves = useConfig().mode !== 'demo' && view !== null && view.run.status !== 'completed'
  const now = useNow(moves ? 1000 : null)
  return children(moves ? Math.floor(drift(view, now) / pace) * pace : 0)
}
