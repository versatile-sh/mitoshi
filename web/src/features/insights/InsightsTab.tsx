import { useMemo } from 'react'
import { useScopeRepo } from '../../app/route'
import { useMedia } from '../../lib/media'
import { useNow } from '../../lib/now'
import { AtTabsEnd, Cell, ErrorState, Segmented, Skeleton, useFirstLoad } from '../../ui'
import { saveCsv } from '../fleet/csv'
import { OPEN, usePicked } from '../fleet/pick'
import { BESIDE } from '../fleet/room'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { SCOPE } from '../scope/tabs'
import { useInsights } from './api'
import { insightsMarkdown, pageBase } from './copy'
import { rankInsights } from './derive'
import { titleOf } from './explain'
import { filterInsights, insightsCsv, noFilter, readInsightFilter, writeInsightFilter } from './fleet'
import { CopyInsight, InsightBody, OpenWorst } from './InsightItem'
import { insightPick } from './pickItem'
import { Ranking } from './Ranking'
import { TestsPanel } from './tests/TestsPanel'
import { noCoverage, type Insight } from './types'
import '../fleet/fleetPage.css'
import './insights.css'
import './fleetInsights.css'

const OpenInsight = ({ i }: { i: Insight }) => (
  <Cell id="insight" size="fill" title={titleOf(i)} data={i} actions={<CopyInsight i={i} />}>
    <div className="pick-open">
      <InsightBody i={i}>
        <OpenWorst i={i} />
      </InsightBody>
    </div>
  </Cell>
)

const Opening = () => (
  <Cell id="insight" size="fill" title="What to do">
    <Skeleton lines={8} />
  </Cell>
)

const Insights = () => {
  const repo = useScopeRepo() ?? ''
  const { data, isLoading, isError, error, refetch } = useInsights()
  const loading = useFirstLoad(isLoading, data !== undefined)
  const both = useMedia(BESIDE)
  const now = useNow(null)
  const [query, change] = usePlaceQuery()
  const filter = useMemo(() => ({ ...noFilter, detectors: readInsightFilter(query).detectors }), [query])
  const insights = useMemo(() => rankInsights(data?.groups ?? []), [data])
  const shown = useMemo(() => filterInsights(insights, filter), [insights, filter])
  const open = usePicked(shown, insightPick)
  const coverage = data?.coverage ?? noCoverage
  const disabled = shown.length === 0

  if (isError && data === undefined)
    return (
      <Cell id="fleet-insights" size="fill" title="By impact">
        <ErrorState error={error} onRetry={refetch} />
      </Cell>
    )
  return (
    <div className="panel-frame pick-frame">
      <Ranking
        insights={insights}
        shown={shown}
        filter={filter}
        coverage={coverage}
        loading={loading}
        room
        one
        picked={both ? (open ? insightPick(open) : '') : null}
        more={[
          {
            label: 'Save as CSV',
            icon: 'download',
            disabled,
            run: () =>
              saveCsv(`mitoshi-insights-${new Date(now).toISOString().slice(0, 10)}.csv`, insightsCsv(shown)),
          },
          {
            label: 'Copy all for AI',
            icon: 'copy',
            disabled,
            copy: () => insightsMarkdown(shown, { base: pageBase(), repo, runs: coverage.runs_analysed }),
          },
        ]}
        onFilter={(next) => change((q) => writeInsightFilter(q, next))}
      />
      {!both ? null : loading ? <Opening /> : open ? <OpenInsight key={insightPick(open)} i={open} /> : null}
    </div>
  )
}

/** What to fix first in the open repository, by the time it costs, with the chosen insight open beside the list; its tests are the other view. */
export const InsightsTab = () => {
  const [query, change] = usePlaceQuery()
  const view = query.get('view') === 'tests' ? 'tests' : 'insights'
  return (
    <div className="fill-host">
      <AtTabsEnd base={SCOPE}>
        <Segmented
          label="Show"
          value={view}
          options={[
            { value: 'insights', label: 'Insights' },
            { value: 'tests', label: 'Tests' },
          ]}
          onChange={(next) =>
            change((q) => {
              q.delete('view')
              q.delete(OPEN)
              if (next === 'tests') q.set('view', next)
            })
          }
        />
      </AtTabsEnd>
      {view === 'tests' ? <TestsPanel /> : <Insights />}
    </div>
  )
}
