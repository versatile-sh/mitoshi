import { useMemo } from 'react'
import { costLists, type CostBy, type CostList } from '../../app/performance'
import { href } from '../../app/route'
import { exact } from '../../lib/chart/forms/exact'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { dateTime, microUsd, pct, plural, sharePct } from '../../lib/format'
import { Badge, Button, Cell, ClipLink, Meter, RepoName, Segmented, Skeleton, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, docsAction } from '../onboarding/empty'
import { Evidence } from '../performance/Evidence'
import { Missing } from '../performance/Missing'
import { NothingFound } from '../performance/NothingFound'
import { partialLine, readsLine, sampledLine } from '../performance/reads'
import type { PanelSize } from '../performance/ViewBody'
import { stateOf } from './derive'
import { noCost } from './noCost'
import {
  budgetsOf,
  nameOfShare,
  type CostMonth,
  type CostWindow,
  type JobCost,
  type Share,
  type Spend,
} from './window'

const lists: Record<CostList, { label: string; one: string; info: string }> = {
  repositories: {
    label: 'Repositories',
    one: 'Repository',
    info: 'What each repository cost in the range, the costliest first. GitHub bills every job in full minutes, and a minute on a larger runner counts more than once.',
  },
  workflows: {
    label: 'Workflows',
    one: 'Workflow',
    info: 'What each workflow cost in the range, the costliest first. GitHub bills every job in full minutes, and a minute on a larger runner counts more than once.',
  },
  runners: {
    label: 'Runners',
    one: 'Runner',
    info: 'What each kind of runner cost in the range, the costliest first. GitHub bills every job in full minutes, and a minute on a larger runner counts more than once.',
  },
  jobs: {
    label: 'Jobs',
    one: 'Job',
    info: 'The jobs that cost the most in the range. A job that runs on several machines counts as one.',
  },
  budgets: {
    label: 'Budgets',
    one: 'Budget of',
    info: 'Each budget of the calendar month beside what was spent and what is expected by the end of it. The one for everything first, then the repositories nearest to theirs.',
  },
}

const Part = ({ name, share }: { name: string; share: number }) => (
  <span className="cost-part">
    <Meter label={`${name}, share of the cost`} value={share} />
    <span className="mono">{sharePct(share)}</span>
  </span>
)

const linkOf = (r: Share): string | null =>
  r.runner ? null : href({ name: 'trends', only: r.repo, ...(r.workflow ? { workflow: r.workflow } : {}) })

const Named = ({ r }: { r: Share }) => {
  const to = linkOf(r)
  const name = nameOfShare(r)
  return to ? (
    <ClipLink className="dt-name row-link" to={to} tip={`The trends of ${name}`}>
      <RepoName repo={r.repo} />
      {r.workflow ? ` · ${r.workflow}` : null}
    </ClipLink>
  ) : (
    <ClipText className="dt-name">{name}</ClipText>
  )
}

const Shares = ({ data, by }: { data: CostWindow; by: CostBy }) => {
  const { rows, waiting } = useFirstRows(data.tables[by], nameOfShare)
  const pulls = useMemo(() => new Map(data.pulls.repositories.map((p) => [p.repo, p])), [data])
  const merged = by === 'repositories'
  return (
    <Table
      label={`Cost by ${lists[by].one.toLowerCase()}`}
      className={merged ? 'cost-rows with-pulls' : 'cost-rows'}
      density="tight"
      sticky
      stack="lines"
    >
      <thead>
        <tr>
          <th scope="col">{lists[by].one}</th>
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
      <tbody style={roomFor(waiting)}>
        {rows.map((r) => {
          const name = nameOfShare(r)
          const perPull = pulls.get(r.repo)?.perPull ?? null
          return (
            <tr key={name}>
              <Td className="col-main">
                <Named r={r} />
              </Td>
              <Td className="col-num mono" label="Runs" unit={r.runs === 1 ? 'run' : 'runs'}>
                {exact('count', r.runs)}
              </Td>
              <Td className="col-num mono" label="Billed min" unit="billed min">
                {exact('count', r.minutes)}
              </Td>
              {merged ? (
                <Td
                  className={perPull === null ? 'col-num mono is-none' : 'col-num mono'}
                  label="Per merged PR"
                  unit="per merged pull request"
                >
                  {perPull === null ? <Missing /> : microUsd(perPull)}
                </Td>
              ) : null}
              <Td className="col-num col-lead mono" label="Cost">
                {microUsd(r.micros)}
              </Td>
              <Td className="col-lead" label="Share" unit="of the cost">
                <Part name={name} share={data.total > 0 ? (100 * r.micros) / data.total : 0} />
              </Td>
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}

const jobKey = (j: JobCost): string => `${j.repo}/${j.workflow}/${j.job}`

const Jobs = ({ jobs }: { jobs: readonly JobCost[] }) => (
  <Table label="Costliest jobs" className="cost-jobs" density="tight" sticky stack="lines">
    <thead>
      <tr>
        <th scope="col">Job</th>
        <Th num tip="How many machines ran it in the range.">
          Times
        </Th>
        <Th num>Cost</Th>
        <th scope="col">Share</th>
      </tr>
    </thead>
    <tbody>
      {jobs.map((j) => (
        <tr key={jobKey(j)}>
          <Td className="col-main">
            <span className="pf-pair">
              <ClipLink
                className="dt-name row-link"
                to={href({ name: 'tuning', only: j.repo, workflow: j.workflow })}
                tip={`What to change in ${j.workflow} of ${j.repo}`}
              >
                {j.job}
              </ClipLink>
              <span className="pf-sub clip">
                <RepoName repo={j.repo} /> · {j.workflow}
              </span>
            </span>
          </Td>
          <Td className="col-num mono" label="Times" unit={j.jobs === 1 ? 'time' : 'times'}>
            {exact('count', j.jobs)}
          </Td>
          <Td className="col-num col-lead mono" label="Cost">
            {microUsd(j.micros)}
          </Td>
          <Td className="col-lead" label="Share" unit="of the cost">
            <Part name={j.job} share={j.shareBps / 100} />
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

const budgetKey = (r: Spend): string => r.repo || 'all'

const Budgets = ({ rows }: { rows: readonly Spend[] }) => (
  <Table label="Budgets of the month" className="cost-budgets" density="tight" sticky stack="lines">
    <thead>
      <tr>
        <th scope="col">{lists.budgets.one}</th>
        <Th num>Spent</Th>
        <Th num>Budget</Th>
        <th scope="col">Used</th>
        <Th num tip="By the end of the month, as the days so far let expect.">
          Expected
        </Th>
        <th scope="col">State</th>
      </tr>
    </thead>
    <tbody>
      {rows.map((r) => {
        const state = stateOf(r.budget)
        const name = r.repo || 'Everything'
        const used = r.budget?.usedPct ?? 0
        return (
          <tr key={budgetKey(r)}>
            <Td className="col-main">
              <span className="dt-name clip">{r.repo ? <RepoName repo={r.repo} /> : name}</span>
            </Td>
            <Td className="col-num col-lead mono" label="Spent" unit="spent">
              {microUsd(r.soFar)}
            </Td>
            <Td className={r.budget ? 'col-num mono' : 'col-num mono is-none'} label="Budget" unit="budget">
              {r.budget ? microUsd(r.budget.micros) : <Missing />}
            </Td>
            <Td className={r.budget ? '' : 'is-none'} label="Used" unit="used">
              <span className="cost-part">
                <Meter
                  label={`${name}, part of the budget that is used`}
                  value={used}
                  tone={state?.tone ?? 'accent'}
                />
                <span className="mono">{pct(used)}</span>
              </span>
            </Td>
            <Td
              className={r.forecast ? 'col-num mono' : 'col-num mono is-none'}
              label="Expected"
              unit="expected"
            >
              {r.forecast ? microUsd(r.forecast.micros) : <Missing />}
            </Td>
            <Td className="col-lead" label="State">
              {state ? (
                <Badge tone={state.tone}>{state.text}</Badge>
              ) : (
                <span className="muted">Not known yet</span>
              )}
            </Td>
          </tr>
        )
      })}
    </tbody>
  </Table>
)

const at = (iso: string): string => dateTime(Date.parse(iso))

const linesOf = (data: CostWindow): string[] => [
  sampledLine(data.coverage),
  data.unpriced > 0
    ? `${plural(data.unpriced, 'run')} ${data.unpriced === 1 ? 'has' : 'have'} no price and ${data.unpriced === 1 ? 'is' : 'are'} not in the totals: no run of the same workflow was read.`
    : '',
  readsLine(data.reads),
  partialLine(data.partialBefore, at),
]

/** Who may set a budget, and how the form opens. */
export type BudgetEdit = { allowed: boolean; open: () => void }

const NoBudget = ({ edit }: { edit: BudgetEdit }) => (
  <GuidedEmpty
    title="No budget for the month"
    why="With a budget this page says whether the month will stay inside it, and on what day it would be spent."
    action={
      edit.allowed
        ? { kind: 'button', label: 'Set a budget', onClick: edit.open, primary: true }
        : docsAction('guide/25-ci-cost.md', 'How a budget is set', '#the-budget-of-a-month')
    }
  />
)

/** `offered` are the lists to choose from with `onList`, all of them when it is left out. */
export type CostTableProps = {
  data: CostWindow | undefined
  month: CostMonth | undefined
  first: boolean
  firstMonth: boolean
  list: CostList
  offered?: readonly CostList[]
  size: PanelSize
  edit: BudgetEdit
  onList?: (list: CostList) => void
}

/** What the money was spent on, by repository, workflow, runner class or job, and the budgets it is held against. */
export const CostTable = (p: CostTableProps) => {
  const { data, month, first, firstMonth, list, offered = costLists, size, edit, onList } = p
  const budgets = useMemo(() => (month ? budgetsOf(month) : []), [month])
  const rows = list === 'budgets' ? budgets : list === 'jobs' ? data?.jobs : data?.tables[list]
  const waits = list === 'budgets' ? firstMonth || !month : first || !data
  const options = offered.map((value) => ({ value, label: lists[value].label }))
  return (
    <Cell
      id="cost-breakdown"
      title="Where the money goes"
      size={size}
      info={lists[list].info}
      data={rows}
      actions={
        <>
          {list === 'budgets' && edit.allowed && budgets.length > 0 ? (
            <Button onClick={edit.open}>Edit</Button>
          ) : null}
          {onList ? (
            <Segmented label="Show the cost by" value={list} options={options} onChange={onList} />
          ) : null}
        </>
      }
    >
      {waits || !rows ? (
        <Skeleton lines={6} />
      ) : rows.length === 0 ? (
        list === 'budgets' ? (
          <NoBudget edit={edit} />
        ) : data ? (
          <NothingFound {...noCost(data)} />
        ) : null
      ) : (
        <div className="pf-slot">
          {list === 'budgets' ? (
            <Budgets rows={budgets} />
          ) : data && list === 'jobs' ? (
            <Jobs jobs={data.jobs} />
          ) : data && list !== 'jobs' ? (
            <Shares data={data} by={list} />
          ) : null}
          {data && list !== 'budgets' ? <Evidence lines={linesOf(data)} /> : null}
        </div>
      )}
    </Cell>
  )
}
