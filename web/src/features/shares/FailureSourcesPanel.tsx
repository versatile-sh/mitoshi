import { useMemo } from 'react'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Cell, Donut, DonutSkeleton, ErrorState, type DonutDatum } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { failuresByRepo } from './byRepo'

export type FailureSourcesPanelProps = {
  id: string
  runs: readonly RunSummary[]
  loading: boolean
  stale: boolean
  error: { error: unknown; retry: () => void } | null
}

const toFailures = (key: string): string => href({ name: 'repo', repo: key, tab: 'failures' })

/** The failed runs of the range split by repository as a donut; each segment opens the failures of its repository. */
export const FailureSourcesPanel = ({ id, runs, loading, stale, error }: FailureSourcesPanelProps) => {
  const slices = useMemo<DonutDatum[]>(
    () => failuresByRepo(runs).map((s) => Object.assign({}, s, { to: toFailures(s.key) })),
    [runs],
  )
  const failed = slices.reduce((sum, s) => sum + s.value, 0)
  return (
    <Cell
      id={id}
      body="chart"
      size="s"
      stale={stale}
      title="Failures by repository"
      info="Failed and timed-out runs of the selected range, split by repository. Select a segment to open the failures of that repository."
      meta={loading ? undefined : plural(failed, 'failed run')}
      data={slices.map((s) => ({ repo: s.key, failed: s.value }))}
    >
      {loading ? (
        <DonutSkeleton />
      ) : error ? (
        <ErrorState error={error.error} onRetry={error.retry} />
      ) : failed === 0 ? (
        <NothingInRange
          title="No failed runs in this range"
          why="The split appears once a run fails inside the selected time range."
        />
      ) : (
        <Donut data={slices} label="Failed runs by repository" unit="failed" />
      )}
    </Cell>
  )
}
