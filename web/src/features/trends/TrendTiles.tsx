import { duration, pct, usd } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Stat, type StatTone } from '../../ui'
import { StatGrid } from '../overview/StatGrid'
import { CiStats } from './CiStats'
import { moveOf, type Goodness, type Move } from './compare'
import type { Summary } from './derive'

export type TrendTilesProps = {
  runs: RunSummary[]
  summary: Summary
  previous: Summary | null
}

const rateTone = (rate: number | null): StatTone =>
  rate === null ? 'neutral' : rate <= 10 ? 'ok' : rate <= 30 ? 'warn' : 'danger'

const deltaOf = (move: Move | null) =>
  move === null ? {} : { delta: { text: move.text, tone: move.tone, ...(move.dir ? { dir: move.dir } : {}) } }

const moveBetween = (now: number | null, before: number | undefined | null, good: Goodness) =>
  deltaOf(before === undefined ? null : moveOf(now, before, good))

/** The headline tiles of the Trends tab; with a previous period each carries its move against it. */
export const TrendTiles = ({ runs, summary: s, previous }: TrendTilesProps) => {
  const prev = previous
  return (
    <StatGrid>
      <Stat
        id="trends-tile-runs"
        title="Runs"
        info="Workflow runs created in the selected range, including runs still going."
        value={String(s.runs)}
        sub={`${s.finished} finished, ${s.failed} failed`}
        {...moveBetween(s.runs, prev?.runs, 'neutral')}
      />
      <Stat
        id="trends-tile-failure"
        title="Failure rate"
        info="Failed and timed-out runs over finished runs. Cancelled runs are left out."
        value={pct(s.failureRate, 0)}
        tone={rateTone(s.failureRate)}
        sub={`${s.finished} finished runs`}
        {...moveBetween(s.failureRate, prev?.failureRate, 'lower')}
      />
      <Stat
        id="trends-tile-p50"
        title="Median duration"
        info="Half of the finished runs complete faster than this."
        value={duration(s.p50)}
        sub={`p95 ${duration(s.p95)}`}
        {...moveBetween(s.p50, prev?.p50, 'lower')}
      />
      <Stat
        id="trends-tile-queue"
        title="Queue time"
        info="Median wait between a run being queued and a runner picking it up."
        value={duration(s.queueP50)}
        sub="p50 wait for a runner"
        {...moveBetween(s.queueP50, prev?.queueP50, 'lower')}
      />
      <Stat
        id="trends-tile-cost"
        title="Cost"
        info="Estimated billed runner cost of the runs in the range, from list prices."
        value={usd(s.costUsd)}
        sub="estimated, list price"
        {...moveBetween(s.costUsd, prev?.costUsd, 'lower')}
      />
      <CiStats runs={runs} loading={false} idPrefix="trends" />
    </StatGrid>
  )
}
