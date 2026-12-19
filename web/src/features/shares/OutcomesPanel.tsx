import { useMemo } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { href } from '../../app/route'
import { setRunFilter } from '../../app/uiSlice'
import { plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { Cell, Donut, DonutSkeleton, type DonutDatum } from '../../ui'
import { NothingInRange } from '../onboarding/empty'
import { FLEET_KEY } from '../runs/filter'
import { outcomeShares } from './outcomes'

export type OutcomesPanelProps = {
  id: string
  runs: readonly RunSummary[]
  loading: boolean
  stale: boolean
  repo?: string
  size?: 's' | 'm'
}

/** How the runs of the range ended, as a donut: passed, failed, cancelled, skipped, still running. Failed, passed and running open the runs list already filtered to them. */
export const OutcomesPanel = ({ id, runs, loading, stale, repo, size = 's' }: OutcomesPanelProps) => {
  const dispatch = useAppDispatch()
  const to = href(repo ? { name: 'runs', repo } : { name: 'runs' })
  const key = repo ?? FLEET_KEY
  const data = useMemo<DonutDatum[]>(
    () =>
      outcomeShares(runs).map(({ filter, ...o }) =>
        filter
          ? Object.assign(o, {
              to,
              onNavigate: () => dispatch(setRunFilter({ repo: key, status: filter, search: '' })),
            })
          : o,
      ),
    [runs, to, key, dispatch],
  )
  return (
    <Cell
      id={id}
      body="chart"
      size={size}
      stale={stale}
      title="Run outcomes"
      info="How the runs that started in the selected range ended. Failed includes timed-out runs. Select Passed, Failed or Running to open the runs list filtered to them."
      meta={loading ? undefined : plural(runs.length, 'run')}
      data={data.map(({ key: k, label, value }) => ({ outcome: k, label, runs: value }))}
    >
      {loading ? (
        <DonutSkeleton />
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
