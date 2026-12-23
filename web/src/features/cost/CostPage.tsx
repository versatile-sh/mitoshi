import { useState } from 'react'
import { useConfig } from '../../app/config'
import { costBys, type CostBy, type CostList, type PerformanceRoute } from '../../app/performance'
import { href } from '../../app/route'
import { exact } from '../../lib/chart/forms/exact'
import { microUsd, pct, plural } from '../../lib/format'
import { sessionOf } from '../../shell/session'
import { Cell, ErrorState, Page, RouteLink, Stat, StatGrid, useFirstLoad, type StatTone } from '../../ui'
import { useIdleRepos } from '../fleet/firstRead'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { GuidedEmpty, NothingInRange, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { NothingFound } from '../performance/NothingFound'
import { ViewBody, ViewRows } from '../performance/ViewBody'
import { BudgetDialog } from './BudgetDialog'
import { costCharts, CostOverTime } from './CostOverTime'
import { CostTable, type BudgetEdit } from './CostTable'
import { bps, forecastText, listsOf, stateOf } from './derive'
import { LostPanel } from './LostPanel'
import { noCost } from './noCost'
import { noJobRead, type CostMonth, type CostWindow } from './window'
import { useCostMonth, useCostWindow, windowCsv } from './windowApi'
import '../performance/performance.css'
import './cost.css'

const monthText = (m: CostMonth): string =>
  m.budget ? `${pct(m.budget.usedPct)} of ${microUsd(m.budget.micros)}` : forecastText(m)

/** What the month and the range cost, what a merged pull request costs, and what was lost. */
export const Figures = ({ data, month }: { data: CostWindow | undefined; month: CostMonth | undefined }) => {
  const tone: StatTone = stateOf(month?.budget ?? null)?.tone ?? 'neutral'
  const lost = data?.lost
  const unread = data !== undefined && noJobRead(data)
  const money = (micros: number | null): string => (unread || micros === null ? 'n/a' : microUsd(micros))
  return (
    <StatGrid>
      <Stat
        id="cost-month"
        title="This month"
        info="What the runs of this calendar month (UTC) cost so far. The bar is the part of the budget that is used."
        value={month ? microUsd(month.soFar) : '–'}
        tone={tone}
        sub={month ? monthText(month) : ''}
        {...(month?.budget ? { gauge: month.budget.usedPct } : {})}
      />
      <Stat
        id="cost-total"
        title="Cost in the range"
        info="Every finished run of the range at your prices. A run whose jobs were not read counts as an average run of its workflow."
        value={data ? money(data.total) : '–'}
        sub={
          data
            ? `${plural(data.runs, 'run')}, ${unread ? 'no job read yet' : `${exact('count', data.minutes)} billed minutes`}`
            : ''
        }
      />
      <Stat
        id="cost-per-pull"
        title="Per merged pull request"
        info="The cost in the range divided by the pull requests merged in it. Runs of every branch count, unless a branch type is picked."
        value={data ? money(data.pulls.perPull) : '–'}
        sub={
          data
            ? data.pulls.merged > 0
              ? `${plural(data.pulls.merged, 'pull request')} merged`
              : 'No pull request merged in the range'
            : ''
        }
      />
      <Stat
        id="cost-lost"
        title="Money lost"
        info="Jobs that ran again, jobs of cancelled runs, and the part of the last minute of each hosted job that it did not use."
        value={lost ? money(lost.micros) : '–'}
        sub={lost ? (unread ? 'No job was read yet' : `${bps(lost.shareBps)} of the cost of the range`) : ''}
      />
    </StatGrid>
  )
}

const NONE = {
  title: 'No completed runs in this range',
  why: 'Cost is counted from completed runs. Widen the time range, or change the filters.',
}

/** The page while no completed run has a cost, or that no workflow ever ran. */
export const NoCompletedRuns = () =>
  useIdleRepos() ? (
    <NothingInRange {...NONE} />
  ) : (
    <GuidedEmpty {...NONE} action={docsAction('guide/25-ci-cost.md', 'How cost is counted')} />
  )

type CostRoute = Extract<PerformanceRoute, { name: 'cost' }>

const stackOf = (list: CostList, offered: readonly CostList[]): CostBy =>
  costBys.find((b) => b === list) ?? costBys.find((b) => offered.includes(b)) ?? 'runners'

type BodyProps = { route: CostRoute; cost: ReturnType<typeof useCostWindow>; edit: BudgetEdit }

const Body = ({ route, cost, edit }: BodyProps) => {
  const { data, isLoading, isError, error, refetch } = cost
  const [query, change] = usePlaceQuery()
  const month = useCostMonth(route.only, route.workflow, route.ref)
  const offered = listsOf(route)
  const list = offered.find((l) => l === route.by) ?? offered[0] ?? 'runners'
  const first = useFirstLoad(isLoading, data !== undefined)
  const firstMonth = useFirstLoad(month.isLoading, month.data !== undefined)
  const failed = isError && data === undefined
  if (failed || (data && !first && data.runs === 0 && data.reads.pending === 0 && !month.data?.soFar))
    return (
      <ViewBody view="cost">
        <Cell id="cost-time" title="Over time" size="fill">
          {failed ? (
            <ErrorState error={error} repo={route.only} onRetry={() => void refetch()} />
          ) : (
            <NoCompletedRuns />
          )}
        </Cell>
      </ViewBody>
    )
  if (data && !first && noJobRead(data))
    return (
      <ViewBody view="cost">
        <Figures data={data} month={month.data} />
        <Cell id="cost-time" title="Over time" size="fill">
          <NothingFound {...noCost(data)} />
        </Cell>
      </ViewBody>
    )
  return (
    <ViewBody view="cost">
      <Figures data={data} month={month.data} />
      <ViewRows className="cost-frame">
        {(size) => (
          <>
            <CostOverTime
              data={data}
              month={month.data}
              monthError={month.isError ? month.error : undefined}
              first={first}
              by={stackOf(list, offered)}
              chart={costCharts.find((c) => c === query.get('chart')) ?? 'days'}
              size={size}
              onChart={(chart) =>
                change((q) => (chart === 'days' ? q.delete('chart') : q.set('chart', chart)))
              }
              onMonth={() => void month.refetch()}
            />
            <LostPanel data={data} first={first} size={size} />
            <CostTable
              data={data}
              month={month.data}
              first={first}
              firstMonth={firstMonth}
              list={list}
              offered={offered}
              size={size}
              edit={edit}
              onList={(by) => change((q) => (by === 'repositories' ? q.delete('by') : q.set('by', by)))}
            />
          </>
        )}
      </ViewRows>
    </ViewBody>
  )
}

/** What the runs cost by day, the month against its budget, and the money that bought nothing. */
export const CostPage = ({ route }: { route: CostRoute }) => {
  const { isAdmin } = sessionOf(useConfig())
  const [editing, setEditing] = useState(false)
  const cost = useCostWindow(route.only, route.workflow, route.ref)
  return (
    <Page
      title="Cost"
      subtitle="What the runs cost at your prices, where the month is going, and what bought nothing."
      width="wide"
      actions={
        <>
          {isAdmin ? (
            <RouteLink className="goes cost-prices" to={href({ name: 'settings', tab: 'cost' })}>
              Prices
            </RouteLink>
          ) : null}
          <CsvLink to={windowCsv(cost.arg)} part={Boolean(route.only ?? route.workflow ?? route.ref)} />
        </>
      }
    >
      <Body route={route} cost={cost} edit={{ allowed: isAdmin, open: () => setEditing(true) }} />
      <BudgetDialog open={editing} onClose={() => setEditing(false)} />
    </Page>
  )
}
