import { useMemo, useState } from 'react'
import { replacePlace } from '../../app/address'
import { useConfig } from '../../app/config'
import { costBys, type CostBy } from '../../app/performance'
import { href } from '../../app/route'
import { RankBars, TimeSeries } from '../../lib/chart'
import { DAY } from '../../lib/chart/chartKit'
import { exact } from '../../lib/chart/forms/exact'
import { dateTime, pct, plural } from '../../lib/format'
import { sessionOf } from '../../shell/session'
import {
  Badge,
  Button,
  Cell,
  ClipLink,
  ErrorState,
  Meter,
  Page,
  RouteLink,
  Segmented,
  Skeleton,
  Stat,
  StatGrid,
  Table,
  Td,
  Th,
  capped,
  useFirstLoad,
  type StatTone,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, NothingInRange, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { partialLine, readsLine, sampledLine } from '../performance/reads'
import { BudgetDialog } from './BudgetDialog'
import { bps, money } from './derive'
import {
  budgetsOf,
  costSeries,
  monthLines,
  nameOfShare,
  STACK_PARTS,
  type BudgetState,
  type CostMonth,
  type CostWindow,
  type Share,
  type Spend,
} from './window'
import { useCostMonth, useCostWindow, windowCsv } from './windowApi'
import '../performance/performance.css'
import './cost.css'

const ROWS = 15
const JOB_ROWS = 10
const BUDGET_ROWS = 4

const byLabel: Record<CostBy, string> = {
  repositories: 'Repository',
  workflows: 'Workflow',
  runners: 'Runner class',
}

const at = (iso: string): string => dateTime(Date.parse(iso))

const dayName = (iso: string): string =>
  new Date(`${iso}T00:00:00Z`).toLocaleDateString(undefined, {
    day: 'numeric',
    month: 'short',
    timeZone: 'UTC',
  })

type State = { text: string; tone: 'ok' | 'warn' | 'danger' }

const chances: Record<'within' | 'possible' | 'over', State> = {
  within: { text: 'Within budget', tone: 'ok' },
  possible: { text: 'May go over', tone: 'warn' },
  over: { text: 'Going over', tone: 'danger' },
}

const stateOf = (b: BudgetState | null): State | null => {
  if (b === null) return null
  if (b.usedPct >= 100) return { text: 'Over budget', tone: 'danger' }
  return b.chance ? chances[b.chance] : null
}

const noForecast = (m: CostMonth): string =>
  m.noForecast === 'unread_days'
    ? 'No forecast: some days of the month were not read'
    : 'No forecast before five whole days are known'

const forecastText = (m: CostMonth): string =>
  m.forecast
    ? `Expected ${money(m.forecast.micros)} by the end, between ${money(m.forecast.low)} and ${money(m.forecast.high)}`
    : noForecast(m)

const Missing = () => <span className="muted">n/a</span>

/** What the month and the range cost, what a merged pull request costs, and what was lost. */
export const Figures = ({ data, month }: { data: CostWindow | undefined; month: CostMonth | undefined }) => {
  const tone: StatTone = stateOf(month?.budget ?? null)?.tone ?? 'neutral'
  const lost = data?.lost
  return (
    <StatGrid>
      <Stat
        id="cost-month"
        title="This month"
        info="What the runs of this calendar month (UTC) cost so far. The bar is the part of the budget that is used."
        value={month ? money(month.soFar) : '–'}
        tone={tone}
        sub={
          month
            ? month.budget
              ? `${pct(month.budget.usedPct)} of ${money(month.budget.micros)}`
              : forecastText(month)
            : ''
        }
        {...(month?.budget ? { gauge: month.budget.usedPct } : {})}
      />
      <Stat
        id="cost-total"
        title="Cost in the range"
        info="Every finished run of the range at your prices. A run whose jobs were not read counts as the mean of its workflow."
        value={data ? money(data.total) : '–'}
        sub={data ? `${plural(data.runs, 'run')}, ${exact('count', data.minutes)} billed minutes` : ''}
      />
      <Stat
        id="cost-per-pull"
        title="Per merged pull request"
        info="The cost of the range divided by the pull requests merged in it, whatever branch each run was for."
        value={data ? (data.pulls.perPull === null ? 'n/a' : money(data.pulls.perPull)) : '–'}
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
        sub={lost ? `${bps(lost.shareBps)} of the cost of the range` : ''}
      />
    </StatGrid>
  )
}

type DaysProps = {
  data: CostWindow | undefined
  by: CostBy
  first: boolean
  onBy: (by: CostBy) => void
}

/** The cost of each day, stacked by what the reader chooses. */
export const Days = ({ data, by, first, onBy }: DaysProps) => {
  const view = useMemo(() => {
    if (!data?.days[0]) return null
    const from = Date.parse(`${data.days[0]}T00:00:00Z`)
    return { axis: { from, to: from + DAY * data.days.length }, series: costSeries(data, by) }
  }, [data, by])
  return (
    <Cell
      id="cost-days"
      title="Cost by day"
      span="full"
      size="m"
      info={`What the runs created on each day (UTC) cost, stacked. Past ${STACK_PARTS} names the smallest are shown together; the table below has them all.`}
      data={data?.bands[by]}
      actions={
        <Segmented
          label="Stack by"
          value={by}
          options={costBys.map((b) => ({ value: b, label: byLabel[b] }))}
          onChange={onBy}
        />
      }
    >
      {first ? (
        <Skeleton lines={6} />
      ) : view && data && data.total > 0 ? (
        <TimeSeries
          label={`Cost per day by ${byLabel[by].toLowerCase()}`}
          axis={view.axis}
          size={DAY}
          form="stack"
          kind="usd"
          series={view.series}
        />
      ) : (
        <NothingInRange
          title="No cost in this range"
          why="Days fill in once completed runs with started jobs fall inside the selected range."
        />
      )}
    </Cell>
  )
}

/** The running total of the month with its forecast. */
export const Month = ({ month, first }: { month: CostMonth | undefined; first: boolean }) => {
  const view = useMemo(() => {
    if (!month?.days[0]) return null
    const from = Date.parse(`${month.days[0]}T00:00:00Z`)
    return { axis: { from, to: from + DAY * month.days.length }, lines: monthLines(month) }
  }, [month])
  return (
    <Cell
      id="cost-month-line"
      title="The month so far"
      size="m"
      info="The running total of the month, and what is expected to the end of it. The forecast learns from the whole days before today, working days and weekends apart; four months in five end inside its range."
      data={month?.days}
      {...(month?.forecast ? { meta: `${month.forecast.confidence} confidence` } : {})}
    >
      {first || !month || !view ? (
        <Skeleton lines={6} />
      ) : (
        <div className="pf-slot">
          <TimeSeries
            label="Running total of the month in dollars, with the forecast"
            axis={view.axis}
            size={DAY}
            form="line"
            kind="usd"
            series={[
              { key: 'spent', label: 'Spent', color: 'var(--chart-mem)', values: view.lines.spent },
              {
                key: 'expected',
                label: 'Expected',
                color: 'var(--chart-mem)',
                values: view.lines.expected,
                before: true,
              },
            ]}
            limit={
              month.budget ? { value: month.budget.micros / month.microsPerUnit, label: 'Budget' } : undefined
            }
          />
          <p className="pf-note">
            {`${forecastText(month)}.`}
            {month.budget?.crossesOn && month.budget.chance !== 'within'
              ? ` At this pace the budget is spent on ${dayName(month.budget.crossesOn)}.`
              : ''}
          </p>
        </div>
      )}
    </Cell>
  )
}

type Edit = { allowed: boolean; open: () => void }

const BudgetRow = ({ r }: { r: Spend }) => {
  const state = stateOf(r.budget)
  const name = r.repo || 'Everything'
  return (
    <li>
      <span className="cost-list-head">
        <ClipText className="dt-name">{name}</ClipText>
        <span className="mono">
          {r.budget ? `${money(r.soFar)} of ${money(r.budget.micros)}` : money(r.soFar)}
        </span>
      </span>
      <Meter
        label={`${name}, part of the budget that is used`}
        value={r.budget?.usedPct ?? 0}
        tone={state?.tone ?? 'accent'}
      />
      <span className="cost-list-foot">
        <span className="pf-note">
          {r.forecast
            ? `Expected ${money(r.forecast.micros)} by the end of the month`
            : 'No forecast for this month yet'}
        </span>
        {state ? <Badge tone={state.tone}>{state.text}</Badge> : null}
      </span>
    </li>
  )
}

/** Each budget of the month beside what was spent of it. */
export const Budgets = ({
  month,
  first,
  edit,
}: {
  month: CostMonth | undefined
  first: boolean
  edit: Edit
}) => {
  const all = month ? budgetsOf(month) : []
  const { rows, hidden } = capped(all, BUDGET_ROWS)
  return (
    <Cell
      id="cost-budgets"
      title="Budgets"
      size="m"
      info="Each budget of a calendar month beside what was spent and what is expected by the end of it. The one for everything first, then the repositories nearest to theirs."
      data={all}
      {...(hidden > 0 ? { meta: `${rows.length} of ${all.length}` } : {})}
      actions={edit.allowed && rows.length > 0 ? <Button onClick={edit.open}>Edit</Button> : undefined}
    >
      {first ? (
        <Skeleton lines={4} />
      ) : rows.length === 0 ? (
        <GuidedEmpty
          title="No budget for the month"
          why="With a budget this page says whether the month will stay inside it, and on what day it would be spent."
          action={
            edit.allowed
              ? { kind: 'button', label: 'Set a budget', onClick: edit.open, primary: true }
              : docsAction('guide/25-ci-cost.md', 'How a budget is set', '#the-budget-of-a-month')
          }
        />
      ) : (
        <ul className="cost-list">
          {rows.map((r) => (
            <BudgetRow key={r.repo || 'all'} r={r} />
          ))}
        </ul>
      )}
    </Cell>
  )
}

const linkOf = (r: Share): string | null =>
  r.runner ? null : href({ name: 'trends', only: r.repo, ...(r.workflow ? { workflow: r.workflow } : {}) })

const linesOf = (data: CostWindow): string[] => [
  sampledLine(data.coverage),
  data.unpriced > 0
    ? `${plural(data.unpriced, 'run')} of workflows without a run that was read have no price and are not in the totals.`
    : '',
  readsLine(data.reads),
  partialLine(data.partialBefore, at),
]

const BreakdownRows = ({ data, by }: { data: CostWindow; by: CostBy }) => {
  const all = data.tables[by]
  const { rows, hidden } = capped(all, ROWS)
  const pulls = new Map(data.pulls.repositories.map((p) => [p.repo, p]))
  const merged = by === 'repositories'
  return (
    <div className="pf-slot">
      <Table
        label={`Cost by ${byLabel[by].toLowerCase()}`}
        className={merged ? 'cost-rows with-pulls' : 'cost-rows'}
        density="tight"
        sticky
        stack
      >
        <thead>
          <tr>
            <th scope="col">{byLabel[by]}</th>
            <Th num>Runs</Th>
            <Th num>Billed min</Th>
            {merged ? (
              <Th num tip="The cost of the repository divided by its pull requests merged in the range.">
                Per merged PR
              </Th>
            ) : null}
            <Th num>Cost</Th>
            <th scope="col">Share</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const name = nameOfShare(r)
            const to = linkOf(r)
            const share = data.total > 0 ? (100 * r.micros) / data.total : 0
            const pull = pulls.get(r.repo)
            return (
              <tr key={name}>
                <Td className="col-main">
                  {to ? (
                    <ClipLink className="dt-name row-link" to={to} tip={name}>
                      {name}
                    </ClipLink>
                  ) : (
                    <ClipText className="dt-name">{name}</ClipText>
                  )}
                </Td>
                <Td className="col-num mono" label="Runs">
                  {r.runs}
                </Td>
                <Td className="col-num mono" label="Billed min">
                  {exact('count', r.minutes)}
                </Td>
                {merged ? (
                  <Td className="col-num mono" label="Per merged PR">
                    {pull && pull.perPull !== null ? money(pull.perPull) : <Missing />}
                  </Td>
                ) : null}
                <Td className="col-num mono" label="Cost">
                  {money(r.micros)}
                </Td>
                <Td label="Share">
                  <span className="cost-part">
                    <Meter label={`${name}, share of the cost`} value={share} />
                    <span className="mono">{pct(share, 1)}</span>
                  </span>
                </Td>
              </tr>
            )
          })}
        </tbody>
      </Table>
      {hidden > 0 ? (
        <p className="pf-note">
          The {ROWS} costliest of {all.length}. The CSV holds every row.
        </p>
      ) : null}
      <Evidence lines={linesOf(data)} />
    </div>
  )
}

/** What each repository, workflow or runner class cost. */
export const Breakdown = ({
  data,
  by,
  first,
}: {
  data: CostWindow | undefined
  by: CostBy
  first: boolean
}) => (
  <Cell
    id="cost-breakdown"
    title={`By ${byLabel[by].toLowerCase()}`}
    span="full"
    size="flow"
    reason="The table is capped at 15 rows, so the panel is as tall as its rows and none is cut off."
    info="What each one cost in the range, costliest first. A billed minute is a job rounded up to a whole minute, times the multiplier of its runner class."
    data={data?.tables[by]}
  >
    {first ? (
      <Skeleton lines={6} />
    ) : data && data.tables[by].length > 0 ? (
      <BreakdownRows data={data} by={by} />
    ) : (
      <NothingInRange title="No cost in this range" why="Rows appear once completed runs fall inside it." />
    )}
  </Cell>
)

const lostRows = [
  {
    key: 'rounding',
    title: 'Rounding up',
    why: 'GitHub bills each job up to a full minute, so fewer and longer jobs lose less.',
  },
  { key: 'reruns', title: 'Jobs that ran again', why: 'They were started again after the first attempt.' },
  { key: 'cancelled', title: 'Cancelled runs', why: 'They had started when their run was cancelled.' },
] as const

/** The money that bought nothing, by why. */
export const Lost = ({ data, first }: { data: CostWindow | undefined; first: boolean }) => (
  <Cell
    id="cost-lost-rows"
    title="Where money is lost"
    size="grow"
    info="A job counts in one row only: a job that ran again is not counted again under cancelled or rounding."
    data={data?.lost}
    actions={<RouteLink to={href({ name: 'tuning', tab: 'waste' })}>See the waste</RouteLink>}
  >
    {first || !data ? (
      <Skeleton lines={4} />
    ) : (
      <ul className="cost-list">
        {lostRows.map(({ key, title, why }) => {
          const p = data.lost[key]
          return (
            <li key={key}>
              <span className="cost-list-head">
                <span className="dt-name">{title}</span>
                <span className="mono">{money(p.micros)}</span>
              </span>
              <Meter label={`${title}, share of the cost`} value={p.shareBps / 100} tone="warn" />
              <span className="pf-note">
                {`${bps(p.shareBps)} of the cost: ${plural(p.jobs, 'job')} of ${plural(p.runs, 'run')}. ${why}`}
              </span>
            </li>
          )
        })}
      </ul>
    )}
  </Cell>
)

/** The jobs that cost the most. */
export const Jobs = ({ data, first }: { data: CostWindow | undefined; first: boolean }) => {
  const { rows } = capped(data?.jobs ?? [], JOB_ROWS)
  return (
    <Cell
      id="cost-jobs"
      title="Costliest jobs"
      size="grow"
      info="The jobs that cost the most in the range, with the shards and the matrix of a job counted as one."
      data={data?.jobs}
    >
      {first ? (
        <Skeleton lines={6} />
      ) : rows.length === 0 ? (
        <NothingInRange title="No cost in this range" why="Jobs appear once completed runs fall inside it." />
      ) : (
        <RankBars
          label="Costliest jobs of the range"
          kind="usd"
          rows={rows.map((j) => ({
            id: `${j.repo}/${j.workflow}/${j.job}`,
            label: j.job,
            value: j.micros / (data?.microsPerUnit ?? 1_000_000),
            note: `${j.repo} · ${j.workflow}, ${bps(j.shareBps)}`,
            to: href({ name: 'tuning', only: j.repo, workflow: j.workflow }),
          }))}
        />
      )}
    </Cell>
  )
}

const Body = ({ by, cost, edit }: { by: CostBy; cost: ReturnType<typeof useCostWindow>; edit: Edit }) => {
  const { data, isLoading, isError, error, refetch } = cost
  const month = useCostMonth()
  const first = useFirstLoad(isLoading, data !== undefined)
  const firstMonth = useFirstLoad(month.isLoading, month.data !== undefined)
  const failed = isError && data === undefined
  if (failed || (data && !first && data.runs === 0 && data.reads.pending === 0 && !month.data?.soFar))
    return (
      <div className="page-body">
        <Cell id="cost-days" title="Cost by day" span="full" size="fill">
          {failed ? (
            <ErrorState error={error} onRetry={() => void refetch()} />
          ) : (
            <GuidedEmpty
              title="No completed runs in this range"
              why="Cost is counted from completed runs. Widen the time range, or follow a repository that ran something."
              action={docsAction('guide/25-ci-cost.md', 'How cost is counted')}
            />
          )}
        </Cell>
      </div>
    )
  return (
    <div className="page-body">
      <Figures data={data} month={month.data} />
      <Days data={data} by={by} first={first} onBy={(v) => replacePlace(href({ name: 'cost', by: v }))} />
      {month.isError && month.data === undefined ? (
        <Cell id="cost-month-line" title="The month so far" span="full" size="s">
          <ErrorState error={month.error} onRetry={() => void month.refetch()} />
        </Cell>
      ) : (
        <div className="pf-grid">
          <Month month={month.data} first={firstMonth} />
          <Budgets month={month.data} first={firstMonth} edit={edit} />
        </div>
      )}
      <Breakdown data={data} by={by} first={first} />
      <div className="pf-grid fill-last">
        <Lost data={data} first={first} />
        <Jobs data={data} first={first} />
      </div>
    </div>
  )
}

/** What the runs cost by day, the month against its budget, and the money that bought nothing. */
export const CostPage = ({ by }: { by: CostBy }) => {
  const { isAdmin } = sessionOf(useConfig())
  const [editing, setEditing] = useState(false)
  const cost = useCostWindow()
  return (
    <Page
      title="CI cost"
      subtitle="What the runs cost at your prices, where the month is going, and what bought nothing."
      width="wide"
      actions={
        <>
          {isAdmin ? <RouteLink to={href({ name: 'settings', tab: 'cost' })}>Prices</RouteLink> : null}
          <CsvLink to={windowCsv(cost.arg)} />
        </>
      }
    >
      <Body by={by} cost={cost} edit={{ allowed: isAdmin, open: () => setEditing(true) }} />
      <BudgetDialog open={editing} onClose={() => setEditing(false)} />
    </Page>
  )
}
