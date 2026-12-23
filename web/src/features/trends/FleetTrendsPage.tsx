import type { PerformanceRoute } from '../../app/performance'
import { exact } from '../../lib/chart/forms/exact'
import { duration, pct } from '../../lib/format'
import { outOf } from '../../lib/rates'
import { noUsual, USUAL_COUNTS } from '../../lib/usual'
import { Cell, ErrorState, Page, Stat, StatGrid, useFirstLoad } from '../../ui'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { NothingInRange } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { ViewBody, ViewRows } from '../performance/ViewBody'
import { moved, type Figures as Counts, type FleetTrends } from './fleet'
import { trendsCsv, useFleetTrends } from './fleetApi'
import { OverTime, trendCharts } from './OverTime'
import { trendLists, WhatChanged } from './WhatChanged'
import '../performance/performance.css'
import './fleet.css'

type TrendsRoute = Extract<PerformanceRoute, { name: 'trends' }>

const beforeText = (text: string | null): string => (text === null ? '' : `${text} in the period before`)

const passedText = (now: Counts, before: Counts | null): string => {
  const runs = outOf(now.success, { of: now.success + now.failure })
  return before && before.successPct !== null ? `${runs}, ${pct(before.successPct, 1)} before` : runs
}

const timed = (s: number | null | undefined): string | null => (typeof s === 'number' ? duration(s) : null)

const usualText = (now: Counts, before: Counts | null): string =>
  now.p50 === null
    ? noUsual(now.success + now.failure)
    : beforeText(timed(before?.p50)) || 'No period before to compare with'

/** The totals of the range beside the same length of time before it. */
export const Figures = ({ data, first }: { data: FleetTrends | undefined; first: boolean }) => {
  const t = data?.totals
  const p50 = t ? moved(t) : null
  const before = t?.before
  const none = first ? '–' : 'n/a'
  return (
    <StatGrid>
      <Stat
        id="trends-p50"
        title="Usual duration"
        info={`${USUAL_COUNTS} The change is against the same length of time just before.`}
        value={timed(t?.now.p50) ?? none}
        sub={t ? usualText(t.now, t.before) : ''}
        {...(p50 ? { delta: p50 } : {})}
      />
      <Stat
        id="trends-p95"
        title="Slowest 5%"
        info="95 of 100 of the same runs took this long or less, and the slowest 5% took longer."
        value={timed(t?.now.p95) ?? none}
        sub={beforeText(timed(before?.p95))}
      />
      <Stat
        id="trends-success"
        title="Success rate"
        info="Runs that passed, out of those that passed or failed. Cancelled and skipped runs do not count. The second figure is the rate of the same length of time just before."
        value={t && t.now.successPct !== null ? pct(t.now.successPct, 1) : none}
        sub={t ? passedText(t.now, t.before) : ''}
      />
      <Stat
        id="trends-runs"
        title="Finished runs"
        info="Every run of the range that finished, whatever its result."
        value={t ? exact('count', t.now.runs) : '–'}
        sub={t ? `${exact('count', t.now.failure)} failed, ${exact('count', t.now.cancelled)} cancelled` : ''}
      />
    </StatGrid>
  )
}

const Body = ({ route, trends }: { route: TrendsRoute; trends: ReturnType<typeof useFleetTrends> }) => {
  const { data, isLoading, isError, error, refetch } = trends
  const [query, change] = usePlaceQuery()
  const first = useFirstLoad(isLoading, data !== undefined)
  const failed = isError && data === undefined
  if (failed || (data && !first && data.totals.now.runs === 0 && data.reads.pending === 0))
    return (
      <ViewBody view="trends">
        <Cell id="trends-time" title="Over time" size="fill">
          {failed ? (
            <ErrorState error={error} repo={route.only} onRetry={() => void refetch()} />
          ) : (
            <NothingInRange
              title="No finished run in this range"
              why="The trends are counted from the runs that finished."
            />
          )}
        </Cell>
      </ViewBody>
    )
  const stale = isError && data !== undefined
  return (
    <ViewBody view="trends">
      <Figures data={data} first={first} />
      <ViewRows className="trends-frame">
        {(size) => (
          <>
            <OverTime
              data={data}
              first={first}
              stale={stale}
              named={!(route.only && route.workflow)}
              chart={trendCharts.find((c) => c === query.get('chart')) ?? 'duration'}
              size={size}
              onChart={(chart) =>
                change((q) => (chart === 'duration' ? q.delete('chart') : q.set('chart', chart)))
              }
            />
            <WhatChanged
              data={data}
              first={first}
              stale={stale}
              asked={trendLists.find((l) => l === query.get('list'))}
              scope={{ repo: route.only !== undefined, workflow: route.workflow !== undefined }}
              size={size}
              csv={trendsCsv(trends.arg, 'changes')}
              onList={(list) => change((q) => q.set('list', list))}
            />
          </>
        )}
      </ViewRows>
    </ViewBody>
  )
}

/** Duration and results of every followed repository over time, and the runs since which a workflow is slower or faster. */
export const FleetTrendsPage = ({ route }: { route: TrendsRoute }) => {
  const trends = useFleetTrends(route.only, route.workflow)
  return (
    <Page
      title="Trends"
      subtitle="How long the workflows take, how often they succeed, and since when."
      width="wide"
      actions={<CsvLink to={trendsCsv(trends.arg)} part={Boolean(route.only ?? route.workflow)} />}
    >
      <Body route={route} trends={trends} />
    </Page>
  )
}
