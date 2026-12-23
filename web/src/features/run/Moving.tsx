import type { ReactNode } from 'react'
import { useNow } from '../../lib/now'
import type { RunView } from '../../model/types'
import { drift } from './derive'

export type MovingProps = { view: RunView | null; pace?: number; children: (drift: number) => ReactNode }

/** The part of a page that moves by itself while a run goes on: drawn again with the seconds since the report, in steps of `pace`, while nothing around it is. Without a run it rests. */
export const Moving = ({ view, pace = 1, children }: MovingProps) => {
  const now = useNow(view && view.run.status !== 'completed' ? 1000 : null)
  return children(view ? Math.floor(drift(view, now) / pace) * pace : 0)
}
