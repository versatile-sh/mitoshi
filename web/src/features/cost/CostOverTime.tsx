import { useContext, useMemo } from 'react'
import { costBys, type CostBy } from '../../app/performance'
import { TimeSeries } from '../../lib/chart'
import { DAY } from '../../lib/chart/chartKit'
import { Cell, ErrorState, OrgScope, Segmented, Skeleton } from '../../ui'
import { NothingFound } from '../performance/NothingFound'
import type { PanelSize } from '../performance/ViewBody'
import { forecastText, monthDay } from './derive'
import { noCost } from './noCost'
import { costSeries, monthLines, STACK_PARTS, type CostMonth, type CostWindow } from './window'

export const costCharts = ['days', 'month'] as const
/** What the chart of Cost draws: the days of the range, or the calendar month with its forecast. */
export type CostChart = (typeof costCharts)[number]

const charts: Record<CostChart, { label: string; info: string }> = {
  days: {
    label: 'By day',
    info: `What the runs created on each day (UTC) cost, stacked. Past ${STACK_PARTS} names the smallest are shown together; the table below has them all.`,
  },
  month: {
    label: 'This month',
    info: 'The running total of the calendar month, and what is expected to the end of it. The forecast learns from the whole days before today, working days and weekends apart; four months in five end inside its range.',
  },
}

const options = costCharts.map((value) => ({ value, label: charts[value].label }))

const stacks: Record<CostBy, string> = {
  repositories: 'Repositories',
  workflows: 'Workflows',
  runners: 'Runners',
}

const stackOptions = costBys.map((value) => ({ value, label: stacks[value] }))

const daysAxis = (days: readonly string[]) => {
  const from = Date.parse(`${days[0] ?? ''}T00:00:00Z`)
  return { from, to: from + DAY * days.length }
}

const Days = ({ data, by }: { data: CostWindow; by: CostBy }) => {
  const org = useContext(OrgScope)
  const view = useMemo(
    () => ({ axis: daysAxis(data.days), series: costSeries(data, by, org) }),
    [data, by, org],
  )
  return (
    <TimeSeries
      label={`Cost of each day by ${by}`}
      axis={view.axis}
      size={DAY}
      form="stack"
      kind="usd"
      series={view.series}
    />
  )
}

const Month = ({ month }: { month: CostMonth }) => {
  const view = useMemo(() => {
    const lines = monthLines(month)
    return {
      axis: daysAxis(month.days),
      series: [
        { key: 'spent', label: 'Spent', color: 'var(--chart-mem)', values: lines.spent },
        {
          key: 'expected',
          label: 'Expected',
          color: 'var(--chart-mem)',
          values: lines.expected,
          before: true,
        },
      ],
    }
  }, [month])
  const crosses = month.budget?.chance === 'within' ? null : (month.budget?.crossesOn ?? null)
  return (
    <div className="cost-month">
      <TimeSeries
        label="Running total of the month in dollars, with the forecast"
        axis={view.axis}
        size={DAY}
        form="line"
        kind="usd"
        series={view.series}
        limit={
          month.budget ? { value: month.budget.micros / month.microsPerUnit, label: 'Budget' } : undefined
        }
      />
      <p className="pf-note">
        {`${forecastText(month)}.`}
        {crosses ? ` At this pace the budget is spent on ${monthDay(crosses)}.` : ''}
      </p>
    </div>
  )
}

/** `onChart` offers the other chart; without it, `onBy` offers what the days are stacked by. */
export type CostOverTimeProps = {
  data: CostWindow | undefined
  month: CostMonth | undefined
  monthError?: unknown
  first: boolean
  by: CostBy
  chart: CostChart
  size: PanelSize
  onChart?: (chart: CostChart) => void
  onBy?: (by: CostBy) => void
  onMonth?: () => void
}

/** The money over time: each day of the range cut by what it was spent on, or the month against its budget. */
export const CostOverTime = (p: CostOverTimeProps) => {
  const { data, month, monthError, first, by, chart, size, onChart, onBy, onMonth } = p
  return (
    <Cell
      id="cost-time"
      title="Over time"
      size={size}
      info={charts[chart].info}
      data={chart === 'month' ? month?.days : data?.bands[by]}
      actions={
        onChart ? (
          <Segmented label="Draw" value={chart} options={options} onChange={onChart} />
        ) : onBy ? (
          <Segmented label="Stack by" value={by} options={stackOptions} onChange={onBy} />
        ) : undefined
      }
    >
      {chart === 'month' ? (
        monthError !== undefined && !month ? (
          <ErrorState error={monthError} {...(onMonth ? { onRetry: onMonth } : {})} />
        ) : month?.days[0] ? (
          <Month month={month} />
        ) : (
          <Skeleton lines={5} />
        )
      ) : first || !data ? (
        <Skeleton lines={5} />
      ) : data.days[0] && data.total > 0 ? (
        <Days data={data} by={by} />
      ) : (
        <NothingFound {...noCost(data)} />
      )}
    </Cell>
  )
}
