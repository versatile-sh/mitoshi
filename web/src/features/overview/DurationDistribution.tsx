import { useMemo } from 'react'
import { Histogram } from '../../lib/chart'
import { plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Cell, ErrorState, Skeleton } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { durationBins } from './metrics'
import './overview.css'

export type DurationDistributionProps = {
  id: string
  runs: readonly RunSummary[]
  loading: boolean
  stale: boolean
  error?: { error: unknown; retry: () => void } | null
  size?: 's' | 'fill'
}

/** How many finished runs took how long, in spans of one width: whether they gather around one duration or several, and how far the slow ones reach. */
export const DurationDistribution = ({
  id,
  runs,
  loading,
  stale,
  error = null,
  size = 's',
}: DurationDistributionProps) => {
  const bins = useMemo(() => durationBins(runs), [runs])
  const total = bins.reduce((sum, b) => sum + b.count, 0)
  return (
    <Cell
      id={id}
      title="Run duration distribution"
      size={size}
      body="chart"
      stale={stale}
      info="Finished runs counted by how long they took. A run that took exactly a boundary counts in the longer span, and the last span holds everything above it. Cancelled and skipped runs are excluded."
      meta={loading || !total ? undefined : plural(total, 'run')}
      data={bins}
    >
      {loading ? (
        <Skeleton lines={5} />
      ) : error ? (
        <ErrorState error={error.error} onRetry={error.retry} />
      ) : !total ? (
        <NothingInRange
          title="No finished runs"
          why="Choose a wider time range or wait for a workflow to finish."
        />
      ) : (
        <div className="hm-chart">
          <Histogram label="Finished runs by duration" kind="seconds" bins={bins} />
        </div>
      )}
    </Cell>
  )
}
