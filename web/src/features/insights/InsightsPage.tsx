import { useMemo } from 'react'
import { duration } from '../../lib/format'
import { Cell, ErrorState, Page, Skeleton } from '../../ui'
import { useInsights } from './api'
import { groupByDetector, totalsOf } from './derive'
import { FindingsTable } from './FindingsTable'
import { SavingsPanel } from './SavingsPanel'
import './insights.css'

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

export const InsightsPage = () => {
  const { data, isLoading, isError, error, refetch } = useInsights()
  const groups = useMemo(() => groupByDetector(data?.groups ?? []), [data])
  const totals = totalsOf(groups)
  const analysed = data?.coverage.runs_analysed ?? 0
  const subtitle = isLoading
    ? 'Reading the analysed runs.'
    : totals.findings === 0
      ? `No findings in ${plural(analysed, 'analysed run', 'analysed runs')} of the selected range.`
      : `${plural(totals.findings, 'finding', 'findings')} across ${plural(totals.detectors, 'detector', 'detectors')} in ${plural(analysed, 'analysed run', 'analysed runs')}${totals.seconds > 0 ? `, could save ${duration(totals.seconds)}` : ''}.`

  return (
    <Page title="Insights" subtitle={subtitle} width="full">
      {isError ? (
        <Cell id="insights-error" title="Findings by detector">
          <ErrorState error={error} onRetry={refetch} />
        </Cell>
      ) : isLoading ? (
        <Cell id="insights-loading" title="Findings by detector" data={[]}>
          <Skeleton lines={8} />
        </Cell>
      ) : (
        <div className="insights-body">
          <FindingsTable groups={groups} analysed={analysed} />
          <SavingsPanel groups={groups} />
        </div>
      )}
    </Page>
  )
}
