import type { RunView } from '../../../model/types'
import type { RunCaches } from '../../performance/cacheUses'
import { buildChart, type Chart } from '../chart'
import { stripOf, type Strip } from './strip'

/** The jobs of a run at one moment: where each is on the time axis, and its steps as pieces. */
export type Moment = { chart: Chart; strips: ReadonlyMap<number, Strip> }

/** A run at so many seconds after it was reported: what ended is worked out once, and only what runs or waits again for each moment. */
export const momentsOf = (
  view: RunView,
  caches: RunCaches | undefined,
  waits: boolean,
): ((drift: number) => Moment) => {
  const chart = buildChart(view, 0, waits)
  const strips = new Map(
    [...chart.rows.values()].map(({ job }) => [job.id, stripOf(job, caches, 0, 0)] as const),
  )
  const first: Moment = { chart, strips }
  return (drift) => {
    if (drift === 0) return first
    const next = buildChart(view, drift, waits, chart)
    const moved = new Map(strips)
    for (const { job } of next.rows.values())
      if (job.status !== 'completed') moved.set(job.id, stripOf(job, caches, drift, 0))
    return { chart: next, strips: moved }
  }
}
