import { useMemo } from 'react'
import { Cell, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { useInsights } from './api'
import { groupByDetector, rankInsights } from './derive'
import { InsightsList } from './InsightsList'
import { SavingsPanel } from './SavingsPanel'
import { useScopeRepo } from '../../app/route'
import { FlakySection } from '../flaky/FlakySection'
import { TestsSection } from './tests/TestsSection'
import './insights.css'

/** Findings of the open repository merged, ranked by the time they cost and each explained with a fix. */
export const InsightsTab = () => {
  const repo = useScopeRepo() ?? ''
  const { data, isLoading, isError, error, refetch } = useInsights()
  const first = useFirstLoad(isLoading, data !== undefined)
  const insights = useMemo(() => rankInsights(data?.groups ?? []), [data])
  const detectors = useMemo(() => groupByDetector(data?.groups ?? []), [data])
  const saves = detectors.some((g) => g.seconds > 0)

  if (isError && data === undefined)
    return (
      <Cell id="insights-error" body="list" title="Insights by impact">
        <ErrorState error={error} onRetry={refetch} />
      </Cell>
    )
  if (first)
    return (
      <Cell id="insights-loading" body="list" title="Insights by impact" data={[]}>
        <Skeleton lines={8} />
      </Cell>
    )
  return (
    <>
      <div className={saves ? 'insights-body has-savings' : 'insights-body'}>
        <InsightsList
          list={insights}
          coverage={
            data?.coverage ?? { runs_considered: 0, runs_analysed: 0, runs_failed: 0, truncated: false, pending: 0 }
          }
        />
        {saves ? <SavingsPanel groups={detectors} /> : null}
      </div>
      <TestsSection />
      {repo ? <FlakySection repo={repo} /> : null}
    </>
  )
}
