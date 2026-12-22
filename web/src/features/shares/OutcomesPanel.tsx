import { useMemo } from 'react'
import { href } from '../../app/route'
import type { RunSummary } from '../../model/types'
import { Cell, Donut, DonutSkeleton, ErrorState, type DonutDatum } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { outcomeShares } from './outcomes'

export type OutcomesPanelProps = {
  id: string
  runs: readonly RunSummary[]
  loading: boolean
  stale: boolean
  repo?: string
  size?: 's' | 'm' | 'fill'
  error?: { error: unknown; retry: () => void } | null
}

/** How the runs of the range ended, as a donut: passed, failed, cancelled, skipped, still running. Failed, passed and running open the runs list already filtered to them. */
export const OutcomesPanel = ({
  id,
  runs,
  loading,
  stale,
  repo,
  size = 's',
  error = null,
}: OutcomesPanelProps) => {
  const data = useMemo<DonutDatum[]>(
    () =>
      outcomeShares(runs).map(({ filter, ...o }) =>
        filter
          ? Object.assign(o, {
              to: href(
                repo ? { name: 'repo', repo, tab: 'runs', status: filter } : { name: 'runs', status: filter },
              ),
            })
          : o,
      ),
    [runs, repo],
  )
  return (
    <Cell
      id={id}
      body="chart"
      size={size}
      stale={stale}
      title="Run outcomes"
      info="How the runs that started in the selected range ended. Failed includes timed-out runs. Select Passed, Failed or Running to open the runs list filtered to them."
      data={data.map(({ key: k, label, value }) => ({ outcome: k, label, runs: value }))}
    >
      {loading ? (
        <DonutSkeleton />
      ) : error ? (
        <ErrorState error={error.error} onRetry={error.retry} />
      ) : runs.length === 0 ? (
        <NothingInRange
          title="No runs in this range"
          why="The split appears once a run starts inside the selected time range."
        />
      ) : (
        <Donut data={data} label="Run outcomes" unit="runs" />
      )}
    </Cell>
  )
}
