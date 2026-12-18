import { useMemo } from 'react'
import { Cell, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { useInsights } from './api'
import { groupByDetector } from './derive'
import { FindingsTable } from './FindingsTable'
import { SavingsPanel } from './SavingsPanel'
import './insights.css'

/** Findings of the open repository grouped by detector, with the time they could save. */
export const InsightsTab = () => {
  const { data, isLoading, isError, error, refetch } = useInsights()
  const first = useFirstLoad(isLoading, data !== undefined)
  const groups = useMemo(() => groupByDetector(data?.groups ?? []), [data])
  const analysed = data?.coverage.runs_analysed ?? 0

  if (isError && data === undefined)
    return (
      <Cell id="insights-error" body="list" title="Findings by detector">
        <ErrorState error={error} onRetry={refetch} />
      </Cell>
    )
  if (first)
    return (
      <Cell id="insights-loading" body="list" title="Findings by detector" data={[]}>
        <Skeleton lines={8} />
      </Cell>
    )
  return (
    <div className="insights-body">
      <FindingsTable groups={groups} analysed={analysed} />
      <SavingsPanel groups={groups} />
    </div>
  )
}
