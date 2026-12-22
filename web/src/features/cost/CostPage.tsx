import { useMemo, type ReactNode } from 'react'
import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import { pct, plural } from '../../lib/format'
import { sessionOf } from '../../shell/session'
import {
  Cell,
  Donut,
  DonutSkeleton,
  ErrorState,
  LinkButton,
  Meter,
  Page,
  RouteLink,
  Skeleton,
  Sparkline,
  Stat,
  StatGrid,
  Table,
  Th,
  capped,
  useFirstLoad,
  type DonutDatum,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, NothingInRange, docsAction } from '../onboarding/empty'
import { csvUrl, useCost } from './api'
import {
  allMinutes,
  bps,
  costShares,
  coverageLine,
  money,
  sharePct,
  sparkOf,
  totalMicros,
  workflowName,
} from './derive'
import type { CostPoint, CostReport, CostRow } from './types'
import '../bounded.css'
import './cost.css'

const ROWS = 15

const Name = ({ text, sub, note }: { text: string; sub?: string; note?: string | undefined }) => (
  <td className="cost-name">
    <span className="cost-line">
      <ClipText className="dt-name" tip={sub ? `${text} · ${sub}` : text}>
        {text}
      </ClipText>
      {sub ? (
        <ClipText className="cost-sub" tabbable={false}>
          {sub}
        </ClipText>
      ) : null}
    </span>
    {note ? <span className="cost-note">{note}</span> : null}
  </td>
)

const ownRunners = (r: CostRow): string | undefined =>
  r.selfHostedMinutes > 0
    ? `${money(r.selfHostedCostMicros)} for ${r.selfHostedMinutes} self-hosted min`
    : undefined

type RowsProps = {
  label: string
  heading: string
  rows: CostRow[]
  totals: CostRow
  name: (r: CostRow) => { text: string; sub?: string }
}

const Rows = ({ label, heading, rows, totals, name }: RowsProps) => (
  <Table label={label} className="cost-breakdown" density="tight" sticky>
    <thead>
      <tr>
        <th scope="col">{heading}</th>
        <Th num>Jobs</Th>
        <Th num tip="Each hosted job rounded up to a whole minute, times the multiplier of its runner class.">
          Billable min
        </Th>
        <Th num tip="Hosted and self-hosted costs together, in USD.">
          Total USD
        </Th>
        <Th num>Share</Th>
      </tr>
    </thead>
    <tbody>
      {rows.map((r) => {
        const n = name(r)
        return (
          <tr key={`${n.text}:${n.sub ?? ''}`}>
            <Name text={n.text} {...(n.sub ? { sub: n.sub } : {})} note={ownRunners(r)} />
            <td className="col-num mono">{r.jobs}</td>
            <td className="col-num mono">{r.billableMinutes}</td>
            <td className="col-num mono">
              <strong>{money(totalMicros(r))}</strong>
            </td>
            <td className="col-num mono">
              <span className="cost-detail">{pct(sharePct(r, totals), 1)}</span>
              <Meter label={`${n.text} share of total cost`} value={sharePct(r, totals)} />
            </td>
          </tr>
        )
      })}
    </tbody>
  </Table>
)

type PanelProps = {
  id: string
  title: string
  info: string
  report: CostReport | undefined
  first: boolean
  stale: boolean
  rows: CostRow[]
  noun: string
  nouns?: string
  heading: string
  name: (r: CostRow) => { text: string; sub?: string }
  span?: 'wide' | 'full' | 'narrow'
  link?: (r: CostRow) => string | undefined
}

const Panel = ({
  id,
  title,
  info,
  report,
  first,
  stale,
  rows,
  noun,
  nouns,
  heading,
  name,
  span = 'full',
  link,
}: PanelProps) => {
  const { rows: shown, hidden } = capped(rows, ROWS)
  const slices = useMemo<DonutDatum[]>(
    () =>
      costShares(rows, name).map((s, i) => {
        const row = rows[i]
        const to = row ? link?.(row) : undefined
        return to ? Object.assign({}, s, { to }) : s
      }),
    [rows, name, link],
  )
  return (
    <Cell
      id={id}
      title={title}
      span={span}
      size="flow"
      reason="The table is capped at 15 rows, so the panel is as tall as its rows and none is cut off."
      info={info}
      meta={first ? undefined : plural(rows.length, noun, nouns)}
      data={rows}
      stale={stale}
    >
      <div className="cost-slot">
        {first ? (
          <>
            <DonutSkeleton />
            <Skeleton lines={4} />
          </>
        ) : report === undefined || rows.length === 0 ? (
          <NothingInRange
            title="No cost in this range"
            why="Rows appear here once completed runs with started jobs fall inside the selected range and filters."
          />
        ) : (
          <>
            <Donut data={slices} label={`Cost ${title.toLowerCase()}`} unit="total cost" format={money} />
            <Rows label={title} heading={heading} rows={shown} totals={report.totals} name={name} />
            {hidden > 0 ? (
              <p className="muted cost-foot">
                The {ROWS} costliest of {rows.length}. The CSV holds every row.
              </p>
            ) : null}
          </>
        )}
      </div>
    </Cell>
  )
}

const Trend = ({
  report,
  first,
  stale,
}: {
  report: CostReport | undefined
  first: boolean
  stale: boolean
}) => {
  const days = useMemo(() => (report?.trend ?? []).toReversed(), [report])
  const { rows: shown, hidden } = capped(days, ROWS)
  return (
    <Cell
      id="cost-trend"
      title="Daily trend"
      span="narrow"
      size="grow"
      info="Cost and billable minutes per UTC day of the runs counted, newest first."
      meta={first ? undefined : plural(days.length, 'day')}
      data={days}
      stale={stale}
    >
      <div className="cost-slot">
        {first ? (
          <Skeleton lines={4} />
        ) : report === undefined || days.length === 0 ? (
          <NothingInRange
            title="No cost in this range"
            why="Days appear here once completed runs fall inside the range."
          />
        ) : (
          <>
            <Sparkline points={sparkOf(report.trend)} label="Daily cost" />
            <Table label="Cost per day" className="cost-list" density="tight">
              <thead>
                <tr>
                  <th scope="col">Day</th>
                  <Th num>Jobs</Th>
                  <Th num>Billable min</Th>
                  <Th num>Cost USD</Th>
                  <Th num>Self-hosted</Th>
                </tr>
              </thead>
              <tbody>
                {shown.map((p: CostPoint) => (
                  <tr key={p.day}>
                    <td className="mono">{p.day}</td>
                    <td className="col-num mono">{p.jobs}</td>
                    <td className="col-num mono">{p.billableMinutes}</td>
                    <td className="col-num mono">{money(p.costMicros)}</td>
                    <td className="col-num mono">
                      {p.selfHostedMinutes > 0
                        ? `${p.selfHostedMinutes} min · ${money(p.selfHostedCostMicros)}`
                        : '–'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </Table>
            {hidden > 0 ? (
              <p className="muted cost-foot">
                The newest {ROWS} of {days.length} days. The CSV holds every day.
              </p>
            ) : null}
          </>
        )}
      </div>
    </Cell>
  )
}

const Drivers = ({
  report,
  first,
  stale,
}: {
  report: CostReport | undefined
  first: boolean
  stale: boolean
}) => {
  const { rows: shown, hidden } = capped(report?.drivers ?? [], ROWS)
  return (
    <Cell
      id="cost-drivers"
      title="Top cost drivers"
      span="narrow"
      size="grow"
      info="The jobs that spend the most, with matrix and shard expansions counted as one job."
      meta={first ? undefined : plural(report?.drivers.length ?? 0, 'job')}
      data={report?.drivers}
      stale={stale}
    >
      <div className="cost-slot">
        {first ? (
          <Skeleton lines={4} />
        ) : report === undefined || report.drivers.length === 0 ? (
          <NothingInRange
            title="No cost in this range"
            why="Jobs appear here once completed runs fall inside the range."
          />
        ) : (
          <Table label="Top cost drivers" className="cost-list" density="tight">
            <thead>
              <tr>
                <th scope="col">Job</th>
                <Th num>Runs</Th>
                <Th num>Billable min</Th>
                <Th num>Cost USD</Th>
                <Th num>Share</Th>
              </tr>
            </thead>
            <tbody>
              {shown.map((d) => (
                <tr key={`${d.repo}/${d.workflow}/${d.job}`}>
                  <Name text={d.job} sub={`${d.repo} · ${workflowName(d)}`} />
                  <td className="col-num mono">{d.jobs}</td>
                  <td className="col-num mono">{d.billableMinutes}</td>
                  <td className="col-num mono">{money(totalMicros(d))}</td>
                  <td className="col-num mono">{bps(d.shareBps)}</td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
        {hidden > 0 ? (
          <p className="muted cost-foot">
            The {ROWS} costliest of {report?.drivers.length}. The CSV holds every row.
          </p>
        ) : null}
      </div>
    </Cell>
  )
}

const Tiles = ({ report }: { report: CostReport | undefined }) => {
  const t = report?.totals
  return (
    <StatGrid>
      <Stat
        id="cost-tile-total"
        title="Total cost · USD"
        info="Hosted and self-hosted cost together."
        value={t ? money(totalMicros(t)) : '–'}
        sub={t ? `${money(t.costMicros)} hosted · ${money(t.selfHostedCostMicros)} self-hosted` : ''}
      />
      <Stat
        id="cost-tile-jobs"
        title="Jobs priced"
        info="Jobs of the completed runs in the range that ran long enough to be priced."
        value={t ? String(t.jobs) : '–'}
        sub={t ? `${allMinutes(t)} runner minutes` : ''}
      />
      <Stat
        id="cost-tile-billable"
        title="Billable minutes"
        info="Each hosted job rounded up to a whole minute, times the multiplier of its runner class. This is what the hosted cost is charged on."
        value={t ? String(t.billableMinutes) : '–'}
        sub={t ? `from ${t.minutes} hosted minutes` : ''}
      />
      <Stat
        id="cost-tile-self"
        title="Self-hosted usage"
        info="Minutes on self-hosted runners, counted apart from the hosted ones at the self-hosted rate."
        value={t ? `${t.selfHostedMinutes} min` : '–'}
        sub={t ? money(t.selfHostedCostMicros) : ''}
      />
    </StatGrid>
  )
}

const repoName = (r: CostRow) => ({ text: r.repo })

const repoRuns = (r: CostRow): string => href({ name: 'runs', repo: r.repo })

const workflowOf = (r: CostRow) => ({ text: workflowName(r), sub: r.repo })

const runnerName = (r: CostRow) => ({ text: r.runner })

const Body = ({ cost }: { cost: ReturnType<typeof useCost> }): ReactNode => {
  const { data: report, isLoading, isError, error, refetch, unnarrowed } = cost
  const first = useFirstLoad(isLoading, report !== undefined)
  const stale = isError && report !== undefined
  if (isError && report === undefined) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (report && report.coverage.runsConsidered === 0 && !first)
    return (
      <GuidedEmpty
        title="No completed runs in this range"
        why="Cost is counted from completed runs. Widen the time range or clear the variables."
        action={docsAction('guide/03-the-portal.md', 'Read about the portal')}
      />
    )
  const common = { report, first, stale }
  return (
    <>
      <Tiles report={report} />
      <div className="cost-grid">
        <Panel
          id="cost-repos"
          title="By repository"
          info="Cost per repository, costliest first."
          rows={report?.repositories ?? []}
          noun="repository"
          nouns="repositories"
          heading="Repository"
          name={repoName}
          link={repoRuns}
          span="narrow"
          {...common}
        />
        <Panel
          id="cost-runners"
          title="By runner class"
          info="Cost per runner class, such as linux, windows, macos or linux-8-cores; self-hosted minutes are one class of their own."
          rows={report?.runners ?? []}
          noun="runner class"
          nouns="runner classes"
          heading="Runner class"
          name={runnerName}
          span="narrow"
          {...common}
        />
        <Panel
          id="cost-workflows"
          title="By workflow"
          info="Cost per workflow of each repository, costliest first."
          rows={report?.workflows ?? []}
          noun="workflow"
          heading="Workflow"
          name={workflowOf}
          {...common}
        />
        <Drivers {...common} />
        <Trend {...common} />
      </div>
      {report ? <p className="muted cost-foot">{coverageLine(report.coverage)}</p> : null}
      {unnarrowed.length > 0 ? (
        <p className="muted cost-foot">
          The server cannot narrow cost by {unnarrowed.join(', ')}: it covers every run of the range.
        </p>
      ) : null}
    </>
  )
}

/** CI usage and estimated cost across the selected range. */
export const CostPage = () => {
  const { isAdmin } = sessionOf(useConfig())
  const cost = useCost()
  return (
    <Page
      title="CI cost"
      subtitle="Estimated spend for completed runs at your configured rates."
      width="wide"
      actions={
        <>
          {isAdmin ? <RouteLink to={href({ name: 'settings', tab: 'cost' })}>Prices</RouteLink> : null}
          <LinkButton href={csvUrl(cost.arg)} icon="download" download>
            CSV
          </LinkButton>
        </>
      }
    >
      <Body cost={cost} />
    </Page>
  )
}
