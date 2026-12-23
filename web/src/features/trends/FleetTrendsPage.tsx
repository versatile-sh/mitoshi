import { useMemo, useState } from 'react'
import { go } from '../../app/navigate'
import type { PerformanceRoute } from '../../app/performance'
import { href, runHref } from '../../app/route'
import { TimeSeries, type SeriesMark } from '../../lib/chart'
import { dateTime, duration, pct, plural, shortSha } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  Chip,
  ClipLink,
  ErrorState,
  Page,
  RelativeTime,
  Segmented,
  Skeleton,
  Stat,
  StatGrid,
  Table,
  Td,
  Th,
  capped,
  useFirstLoad,
} from '../../ui'
import { GuidedEmpty, NothingInRange, docsAction } from '../onboarding/empty'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { RepoFilter } from '../performance/RepoFilter'
import { partialLine, readsLine } from '../performance/reads'
import {
  bySwing,
  markText,
  moved,
  RATE_RUNS,
  resultNote,
  resultsOver,
  rollingRate,
  runsOf,
  timedNote,
  wayOf,
  type Change,
  type FleetTrends,
  type Group,
} from './fleet'
import { trendsCsv, useFleetTrends } from './fleetApi'
import '../performance/performance.css'
import './fleet.css'

type TrendsRoute = Extract<PerformanceRoute, { name: 'trends' }>

const GROUP_ROWS = 15
const CHANGE_ROWS = 8

const at = (iso: string): string => dateTime(Date.parse(iso))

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
        title="Median duration"
        info="Half of the successful runs of the range took this long or less. The change is against the same length of time just before."
        value={t && t.now.p50 !== null ? duration(t.now.p50) : none}
        sub={
          before && before.p50 !== null
            ? `${duration(before.p50)} in the period before`
            : 'No period to compare with'
        }
        {...(p50 ? { delta: p50 } : {})}
      />
      <Stat
        id="trends-p95"
        title="Slowest 5%"
        info="95 of 100 successful runs of the range took this long or less (p95)."
        value={t && t.now.p95 !== null ? duration(t.now.p95) : none}
        sub={
          before && before.p95 !== null
            ? `${duration(before.p95)} in the period before`
            : 'No period to compare with'
        }
      />
      <Stat
        id="trends-success"
        title="Success rate"
        info="Runs that succeeded, out of those that succeeded or failed. Cancelled runs are not counted."
        value={t && t.now.successPct !== null ? pct(t.now.successPct, 1) : none}
        sub={
          before && before.successPct !== null
            ? `${pct(before.successPct, 1)} in the period before`
            : 'No period to compare with'
        }
      />
      <Stat
        id="trends-runs"
        title="Finished runs"
        info="Every run of the range that finished, whatever its result."
        value={t ? String(t.now.runs) : '–'}
        sub={t ? `${t.now.failure} failed, ${t.now.cancelled} cancelled` : ''}
      />
    </StatGrid>
  )
}

/** Duration, results and success rate over time. */
export const Charts = ({ data, named }: { data: FleetTrends; named: boolean }) => {
  const b = data.buckets
  const { axis, size, marks, time, band, results, rate } = useMemo(() => {
    const step = data.bucketS * 1000
    const from = Date.parse(data.buckets[0]?.at ?? data.since)
    const p50 = data.buckets.map((x) => x.p50)
    const median = data.totals.now.p50
    return {
      size: step,
      axis: { from, to: Math.max(Date.parse(data.until), from + step * data.buckets.length) },
      marks: data.changes.map((c): SeriesMark => ({ t: Date.parse(c.at), label: markText(c, named) })),
      time: [
        {
          key: 'p50',
          label: 'Median',
          color: 'var(--viz-1)',
          values: p50,
          ...(median === null ? {} : { total: duration(median) }),
        },
      ],
      band: { label: 'Median to p95', top: 'p95', low: p50, high: data.buckets.map((x) => x.p95) },
      results: resultsOver(data.buckets),
      rate: [
        { key: 'rate', label: 'Success rate', color: 'var(--success)', values: rollingRate(data.buckets) },
      ],
    }
  }, [data, named])
  return (
    <>
      <Cell
        id="trends-duration"
        title="Duration"
        span="full"
        size="m"
        info="The median of the successful runs of each interval, with a band up to the p95. A mark on the axis is the first run since which a workflow is slower or faster."
        data={b}
      >
        <TimeSeries
          label="Median duration of the successful runs over time, with a band up to the p95"
          axis={axis}
          size={size}
          form="line"
          kind="seconds"
          series={time}
          band={band}
          marks={marks}
          note={(i) => timedNote(b[i])}
        />
      </Cell>
      <div className="pf-grid">
        <Cell
          id="trends-results"
          title="Runs by result"
          size="m"
          info="How many runs finished in each interval, and how."
          data={b}
        >
          <TimeSeries
            label="Runs finished over time by result"
            axis={axis}
            size={size}
            form="stack"
            kind="count"
            series={results}
          />
        </Cell>
        <Cell
          id="trends-success-rate"
          title="Success rate"
          size="m"
          info={`Runs that succeeded out of the last ${RATE_RUNS} that succeeded or failed, at each interval. One failure in a quiet hour moves it by a step, not to zero.`}
          data={b}
        >
          <TimeSeries
            label="Success rate over time"
            axis={axis}
            size={size}
            form="line"
            kind="percent"
            series={rate}
            note={(i) => resultNote(b[i])}
          />
        </Cell>
      </div>
    </>
  )
}

const scopeHref = (repo: string, workflow?: string): string =>
  href({ name: 'trends', only: repo, ...(workflow ? { workflow } : {}) })

const Steps = ({ changes }: { changes: Change[] }) => {
  const now = useNow(60_000)
  const { rows, hidden } = capped(changes, CHANGE_ROWS)
  return (
    <div className="pf-slot">
      <Table label="Workflows that got slower or faster" className="trend-steps" density="tight" sticky stack>
        <thead>
          <tr>
            <th scope="col">Workflow</th>
            <th scope="col">Since</th>
            <Th num tip="The medians of the runs before and after the first run of the change.">
              Median
            </Th>
            <Th num>Change</Th>
            <Th num tip="How many runs are on each side of the change.">
              Runs
            </Th>
          </tr>
        </thead>
        <tbody>
          {rows.map((c) => (
            <tr key={`${c.repo}/${c.workflow}/${c.event}/${c.at}`}>
              <Td className="col-main">
                <span className="pf-name">
                  <ClipLink
                    className="dt-name row-link"
                    to={scopeHref(c.repo, c.workflow)}
                    tip={`${c.repo} · ${c.workflow}`}
                  >
                    {c.repo} · {c.workflow}
                  </ClipLink>
                  <span className="pf-sub">{runsOf(c)}</span>
                </span>
              </Td>
              <Td label="Since">
                <span className="trend-first">
                  <ClipLink
                    to={runHref(c.run)}
                    tip={`Run #${c.number} of ${c.repo}, commit ${shortSha(c.sha)}, the first of the change`}
                  >
                    #{c.number} <span className="mono">{shortSha(c.sha)}</span>
                  </ClipLink>
                  <span className="muted">
                    <RelativeTime at={c.at} now={now} />
                  </span>
                </span>
              </Td>
              <Td className="col-num mono" label="Median">
                {duration(c.before)} to {duration(c.after)}
              </Td>
              <Td className="col-num" label="Change">
                <Badge tone={wayOf(c) === 'slower' ? 'danger' : 'ok'}>
                  {`${Math.abs(Math.round(c.deltaPct))}% ${wayOf(c)}`}
                </Badge>
              </Td>
              <Td className="col-num mono" label="Runs">
                {c.runsBefore} · {c.runsAfter}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {hidden > 0 ? (
        <p className="pf-note">
          The newest {CHANGE_ROWS} of {changes.length}. The CSV of the changes holds every one.
        </p>
      ) : null}
    </div>
  )
}

type Grouping = 'workflows' | 'repositories'

const groupings: { value: Grouping; label: string }[] = [
  { value: 'workflows', label: 'Workflows' },
  { value: 'repositories', label: 'Repositories' },
]

const Compared = ({ rows: all, grouping, lines }: { rows: Group[]; grouping: Grouping; lines: string[] }) => {
  const { rows, hidden } = useMemo(() => capped(bySwing(all), GROUP_ROWS), [all])
  return (
    <div className="pf-slot">
      <Table label="Compared with the period before" className="trend-groups" density="tight" sticky stack>
        <thead>
          <tr>
            <th scope="col">{grouping === 'workflows' ? 'Workflow' : 'Repository'}</th>
            <Th num>Runs</Th>
            <Th num>Median</Th>
            <Th
              num
              tip="Against the same length of time just before. Empty with fewer than five runs on a side."
            >
              Change
            </Th>
            <Th num tip="95 of 100 successful runs took this long or less.">
              p95
            </Th>
            <Th num>Success</Th>
          </tr>
        </thead>
        <tbody>
          {rows.map((g) => {
            const delta = moved(g)
            const name = grouping === 'workflows' ? `${g.repo} · ${g.workflow}` : g.repo
            return (
              <tr key={name}>
                <Td className="col-main">
                  <ClipLink
                    className="dt-name row-link"
                    to={scopeHref(g.repo, grouping === 'workflows' ? g.workflow : undefined)}
                    tip={name}
                  >
                    {name}
                  </ClipLink>
                </Td>
                <Td className="col-num mono" label="Runs">
                  {g.now.runs}
                </Td>
                <Td className="col-num mono" label="Median">
                  {duration(g.now.p50)}
                </Td>
                <Td className="col-num mono" label="Change">
                  {delta === null ? (
                    <span className="muted">n/a</span>
                  ) : (
                    <span className={`trend-delta tone-${delta.tone}`}>{delta.text}</span>
                  )}
                </Td>
                <Td className="col-num mono" label="p95">
                  {duration(g.now.p95)}
                </Td>
                <Td className="col-num mono" label="Success">
                  {pct(g.now.successPct)}
                </Td>
              </tr>
            )
          })}
        </tbody>
      </Table>
      {hidden > 0 ? (
        <p className="pf-note">
          The {GROUP_ROWS} that moved the most of {all.length}. The CSV holds every one.
        </p>
      ) : null}
      <Evidence lines={lines} />
    </div>
  )
}

const NoSteps = () => (
  <NothingInRange
    title="No workflow got slower or faster"
    why="A change is named when the runs after it differ from those before it by more than their usual spread, and by at least 15% and 20 seconds, with five runs on each side."
  />
)

type TrendsRead = ReturnType<typeof useFleetTrends>
type ReadProps = { trends: TrendsRead; first: boolean }

/** The runs since which a workflow is slower or faster. */
export const Changed = ({ trends: { data, isError, arg }, first }: ReadProps) => (
  <Cell
    id="trends-changes"
    title="Since when"
    span="full"
    size="flow"
    reason="At most eight changes are listed, so the panel is as tall as its rows."
    info="The first run since which a workflow takes longer or less than before, found with a rank test that allows for noise. Runs are compared with runs of the same event only."
    meta={first ? undefined : plural(data?.changes.length ?? 0, 'change')}
    data={data?.changes}
    stale={isError && data !== undefined}
    actions={<CsvLink to={trendsCsv(arg, 'changes')} part />}
  >
    {first || !data || (data.changes.length === 0 && data.reads.pending > 0) ? (
      <Skeleton lines={3} />
    ) : data.changes.length ? (
      <Steps changes={data.changes} />
    ) : (
      <NoSteps />
    )}
  </Cell>
)

/** Each workflow or repository beside the same length of time just before. */
export const Against = ({ trends: { data, isError }, first }: ReadProps) => {
  const [grouping, setGrouping] = useState<Grouping>('workflows')
  const rows = (grouping === 'workflows' ? data?.workflows : data?.repositories) ?? []
  return (
    <Cell
      id="trends-compared"
      title="Against the period before"
      span="full"
      size="grow"
      info="Each workflow or repository beside the same length of time just before, those with the most time gained or lost first."
      data={rows}
      stale={isError && data !== undefined}
      actions={<Segmented label="Compare" value={grouping} options={groupings} onChange={setGrouping} />}
    >
      {first || !data ? (
        <Skeleton lines={6} />
      ) : (
        <Compared
          rows={rows}
          grouping={grouping}
          lines={[readsLine(data.reads), partialLine(data.partialBefore, at)]}
        />
      )}
    </Cell>
  )
}

const Body = ({ route, trends }: { route: TrendsRoute; trends: TrendsRead }) => {
  const { data, isLoading, isError, error, refetch } = trends
  const first = useFirstLoad(isLoading, data !== undefined)
  const failed = isError && data === undefined
  if (failed || (data && !first && data.totals.now.runs === 0 && data.reads.pending === 0))
    return (
      <div className="page-body">
        <Cell id="trends-duration" title="Duration" span="full" size="fill">
          {failed ? (
            <ErrorState error={error} onRetry={() => void refetch()} />
          ) : (
            <GuidedEmpty
              title="No finished run in this range"
              why="The trends are counted from the runs that finished. Widen the time range, or choose another repository."
              action={docsAction('guide/03-the-portal.md', 'Read about the portal')}
            />
          )}
        </Cell>
      </div>
    )
  return (
    <div className="page-body">
      <Figures data={data} first={first} />
      {first || !data ? (
        <Cell id="trends-duration" title="Duration" span="full" size="m" body="chart">
          <Skeleton lines={6} />
        </Cell>
      ) : (
        <Charts data={data} named={!route.workflow} />
      )}
      <Changed trends={trends} first={first} />
      <Against trends={trends} first={first} />
    </div>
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
      actions={
        <>
          {route.only && route.workflow ? (
            <Chip
              icon="workflow"
              removeLabel={`Show every workflow of ${route.only}`}
              onRemove={() => go(href({ name: 'trends', ...(route.only ? { only: route.only } : {}) }))}
            >
              {route.workflow}
            </Chip>
          ) : null}
          <RepoFilter
            only={route.only}
            known={trends.data?.repositories.map((r) => r.repo) ?? []}
            onSelect={(repo) => go(href({ name: 'trends', ...(repo ? { only: repo } : {}) }))}
          />
          <CsvLink to={trendsCsv(trends.arg)} part={Boolean(route.only)} />
        </>
      }
    >
      <Body route={route} trends={trends} />
    </Page>
  )
}
