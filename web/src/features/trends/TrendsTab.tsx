import { useMemo, useRef, useState, type ReactNode } from 'react'
import { setCompare, useCompare } from '../../app/compare'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { count, dateTime, duration, pct, plural, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import { panelParam } from '../../lib/panelLink'
import { failedOf } from '../../lib/rates'
import type { RunSummary } from '../../model/types'
import {
  Cell,
  Delta,
  ErrorState,
  Icon,
  Meter,
  Segmented,
  Skeleton,
  Switch,
  Table,
  Th,
  Tip,
  useFirstLoad,
} from '../../ui'
import { useFade } from '../../ui/fade'
import { ExportsBanner } from '../exports/ExportsBanner'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { useExtensionParts } from '../extensions/parts'
import { ClipText } from '../fleet/ClipText'
import { docsAction, GuidedEmpty, NothingInRange, routeAction } from '../onboarding/empty'
import { DurationDistribution } from '../overview/DurationDistribution'
import { QueuePanels } from '../queue/QueuePanels'
import { RUN_LIMIT, useRepoRuns } from './api'
import { overlayValues } from './compare'
import {
  bucketsFor,
  failureOf,
  summarize,
  TREND_MIN_PCT,
  workflowStats,
  type Bucket,
  type Frame,
  type Summary,
} from './derive'
import { DurationByWorkflow } from './DurationByWorkflow'
import { isMixed, OWN_LINES } from './durations'
import { Jobs, Runners } from './Jobs'
import { CostChart, DurationChart, FailureRateChart, RunsChart, WaitChart, type Previous } from './parts'
import { Reliability } from './Reliability'
import { trendsViews, viewOfPanel } from './repoViews'
import { useComparison, type Comparison } from './useComparison'
import './trends.css'

type Metric = {
  id: string
  title: string
  meta?: string
  info: string
  chart: ReactNode
}

type Overlay = Record<'runs' | 'p50' | 'failure', Previous>

const overlayOf = (frame: Frame, comparison: Comparison): Partial<Overlay> => {
  if (comparison.state !== 'ready') return {}
  const { buckets, shiftMs, summary } = comparison
  const over = (pick: (b: Bucket) => number | null, total: string): Previous => ({
    values: overlayValues(frame.buckets, buckets, shiftMs, pick),
    total,
  })
  return {
    runs: over((b) => b.runs, String(summary.runs)),
    p50: over((b) => b.p50, duration(summary.p50)),
    failure: over(failureOf, pct(summary.failureRate, 1)),
  }
}

const Waiting = ({ summary, repo }: { summary: Summary; repo: string }) =>
  summary.running > 0 ? (
    <GuidedEmpty
      title="No run has passed or failed yet"
      why={`${plural(summary.running, 'run of this range is', 'runs of this range are')} still running. This chart fills in as soon as one is done.`}
      action={routeAction({ name: 'repo', repo, tab: 'runs' }, 'Watch the running runs')}
    />
  ) : (
    <NothingInRange
      title="No run passed or failed"
      why="Every run of this range was cancelled or skipped, and those do not count here."
    />
  )

const noPrice = (
  <GuidedEmpty
    title="No priced runs"
    why={
      <>
        Cost needs runners with a known price. Set <code>cost.prices</code> in mitoshi.yaml for runners of
        your own.
      </>
    }
    action={docsAction('CONFIG.md', 'Read the cost settings', '#cost')}
  />
)

const noWait = (
  <NothingInRange
    title="No wait was reported"
    why="The wait shows once the jobs of a finished run were read."
  />
)

type ChartsProps = {
  frame: Frame
  runs: readonly RunSummary[]
  summary: Summary
  repo: string
  comparison: Comparison
  stale: boolean
}

const metricsOf = (
  { frame, runs, summary, repo, comparison }: ChartsProps,
  over: Partial<Overlay>,
): Metric[] => {
  const waiting = summary.finished === 0 ? <Waiting summary={summary} repo={repo} /> : null
  const mixed = isMixed(runs)
  return [
    {
      id: 'trends-runs',
      title: 'Runs by result',
      info: 'Runs by the interval they started in, stacked by how they ended. Failures stand on the baseline, so their heights compare. Failed includes timed-out runs.',
      chart: <RunsChart frame={frame} runs={runs} previous={over.runs} />,
    },
    {
      id: 'trends-failures',
      title: 'Failure rate',
      ...(waiting ? {} : { meta: failedOf({ failed: summary.failed, of: summary.finished }) }),
      info: 'Runs that failed or timed out, out of those that passed or failed, in each interval. Cancelled and skipped runs do not count, and a gap is an interval in which no run passed or failed.',
      chart: waiting ?? <FailureRateChart frame={frame} summary={summary} previous={over.failure} />,
    },
    {
      id: 'trends-duration',
      title: 'Run duration',
      ...(mixed || waiting ? {} : { meta: `slowest 5%: ${duration(summary.p95)}` }),
      info: mixed
        ? `How long the runs of each interval that passed or failed usually took, workflow by workflow: half of them took this long or less. The ${OWN_LINES} workflows that ran most have a line each, the others share a grey one, and the figure under a name is where its line ends. Click a name to take its line off: the scale then follows the lines that are left.`
        : 'How long the runs of each interval that passed or failed took. The line is the usual time: half of them took this long or less. The band reaches up to the slowest 5%.',
      chart:
        waiting ??
        (mixed ? (
          <DurationByWorkflow
            frame={frame}
            runs={runs}
            before={comparison.state === 'ready' ? comparison : undefined}
          />
        ) : (
          <DurationChart frame={frame} summary={summary} previous={over.p50} />
        )),
    },
    {
      id: 'trends-wait',
      title: 'Waiting time',
      ...(summary.queueP50 === null ? {} : { meta: `usually ${duration(summary.queueP50)}` }),
      info: 'How long the runs of each interval usually waited for a runner: half of them waited this long or less. Runs without a reported wait are left out.',
      chart: waiting ?? (summary.queueP50 === null ? noWait : <WaitChart frame={frame} />),
    },
    {
      id: 'trends-cost',
      title: 'Estimated cost',
      ...(summary.costUsd === null ? {} : { meta: `${usd(summary.costUsd)} in range` }),
      info: 'What the runs that started in each interval cost at list prices, in US dollars. A gap is an interval without a run that has a price.',
      chart: summary.costUsd === null ? noPrice : <CostChart frame={frame} />,
    },
  ]
}

const Charts = (props: ChartsProps) => {
  const { frame, runs, comparison, stale } = props
  const over = useMemo(() => overlayOf(frame, comparison), [frame, comparison])
  const panels = metricsOf(props, over).map((m) => (
    <Cell
      key={m.id}
      id={m.id}
      size="fill"
      body="chart"
      title={m.title}
      info={m.info}
      meta={m.meta}
      stale={stale}
      data={frame.buckets.map((b) => ({
        from: new Date(b.start).toISOString(),
        runs: b.runs,
        finished: b.finished,
        failed: b.failed,
        p50_s: b.p50,
        p95_s: b.p95,
        queue_p50_s: b.queueP50,
        cost_usd: b.costUsd,
      }))}
    >
      <div className="hm-chart">{m.chart}</div>
    </Cell>
  ))
  return (
    <div className="panel-frame tr-charts">
      {panels.slice(0, 3)}
      <DurationDistribution id="trends-bands" size="fill" runs={runs} loading={false} stale={stale} />
      {panels.slice(3)}
    </div>
  )
}

const Workflows = ({ runs, stale }: { runs: RunSummary[]; stale: boolean }) => {
  const stats = useMemo(() => workflowStats(runs), [runs])
  const top = Math.max(1, ...stats.map((s) => s.p95 ?? 0))
  return (
    <Cell
      id="trends-workflows"
      size="fill"
      title="Workflows"
      info="Every workflow with a run in the range. The one that usually takes longest stands first."
      meta={count(stats.length)}
      data={stats}
      stale={stale}
    >
      <Table label="Workflows, the slowest first" className="tr-lines" sticky>
        <thead>
          <tr>
            <Th>Workflow</Th>
            <Th num className="tr-w-count">
              Runs
            </Th>
            <Th
              num
              className="tr-w-count"
              tip="Runs that failed or timed out, out of those that passed or failed."
            >
              Failed
            </Th>
            <Th
              className="tr-w-time is-wide"
              tip="The first figure is the usual time: half of the runs took this long or less. The second is what the slowest 5% reach, and the bar shows it on one scale for every row."
            >
              Usual and slowest 5%
            </Th>
            <Th
              num
              className="tr-w-count tr-opt"
              tip="The usual time of the newer half of the runs against that of the older half. It needs four finished runs."
            >
              Change
            </Th>
          </tr>
        </thead>
        <tbody>
          {stats.map((s) => (
            <tr key={s.workflow}>
              <td>
                <ClipText className="trends-label">{s.workflow}</ClipText>
              </td>
              <td className="col-num mono">{s.runs}</td>
              <td className="col-num mono">
                {s.finished === 0 ? '–' : `${count(s.failed)} of ${count(s.finished)}`}
              </td>
              <td>
                <span className="trends-bar is-pair">
                  <Meter
                    label={`The slowest 5% of ${s.workflow} took ${duration(s.p95)} or more`}
                    value={(100 * (s.p95 ?? 0)) / top}
                    tone="neutral"
                  />
                  <span className="mono">
                    {duration(s.p50)} · {duration(s.p95)}
                  </span>
                </span>
              </td>
              <td className="col-num tr-opt">
                <Delta pct={s.trendPct} floor={TREND_MIN_PCT} steady />
              </td>
            </tr>
          ))}
        </tbody>
      </Table>
    </Cell>
  )
}

const Compared = ({ comparison }: { comparison: Comparison }) => {
  switch (comparison.state) {
    case 'loading':
      return 'Reading the previous period'
    case 'blocked':
      return (
        <>
          Not compared
          <Tip tip={comparison.reason} placement="below" align="start">
            <Icon name="info" size={14} label="Why the periods are not compared" />
          </Tip>
        </>
      )
    case 'ready':
      return (
        <ClipText>{`Dotted: ${dateTime(comparison.span.from)} to ${dateTime(comparison.span.to)}`}</ClipText>
      )
    default:
      return null
  }
}

const Compare = ({ comparison }: { comparison: Comparison }) => {
  const compare = useCompare()
  return (
    <div className="tr-compare">
      <Switch label="Compare with the previous period" checked={compare} onChange={setCompare} />
      <span className="tr-compare-state" role="status">
        <Compared comparison={comparison} />
      </span>
    </div>
  )
}

const countOf = (summary: Summary, cutOff: boolean): string =>
  [
    plural(summary.runs, 'run'),
    ...(summary.finished < summary.runs ? [`${count(summary.finished)} passed or failed`] : []),
    ...(cutOff ? [`the newest ${RUN_LIMIT} of the range`] : []),
  ].join(' · ')

/** How a repository moves over the selected range: its charts on one screen, its workflows, and the views that explain them. */
export const TrendsTab = ({ repo }: { repo: string }) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const now = useNow(60_000)
  const [wanted, setWanted] = useState(() => viewOfPanel(panelParam()))
  const extended = useExtensionParts().panels.some((p) => p.on.includes('repository'))
  const view = wanted === 'extensions' && !extended ? 'charts' : wanted
  const { data, runs, held, isLoading, isError, error, refetch } = useRepoRuns(repo)
  const first = useFirstLoad(isLoading, data !== undefined)
  const summary = useMemo(() => summarize(runs), [runs])
  const cutOff = held >= RUN_LIMIT
  const frame = useMemo(
    () => bucketsFor(runs, time, mode !== 'demo', now, cutOff),
    [runs, time, mode, cutOff, now],
  )
  const comparison = useComparison(repo, runs, frame.sizeMs)
  const stale = isError && data !== undefined
  const body = (): ReactNode => {
    if (view === 'extensions') return <ExtensionPanels on="repository" repo={repo} />
    if (view === 'jobs') return <Jobs repo={repo} />
    if (view === 'runners') return <Runners repo={repo} />
    if (view === 'queue') return <QueuePanels repo={repo} />
    if (isError && data === undefined)
      return (
        <Cell id="trends-error" size="fill" title="Trends">
          <ErrorState error={error} onRetry={() => void refetch()} />
        </Cell>
      )
    if (first)
      return (
        <Cell id="trends-loading" size="fill" title="Trends" data={[]}>
          <Skeleton lines={8} />
        </Cell>
      )
    if (runs.length === 0)
      return (
        <Cell id="trends-empty" size="fill" title="Trends" data={[]}>
          <NothingInRange
            title="No runs in this range"
            why="This repository has no run inside the selected time range and filters."
          />
        </Cell>
      )
    if (view === 'workflows') return <Workflows runs={runs} stale={stale} />
    if (view === 'health') return <Reliability runs={runs} />
    return (
      <Charts frame={frame} runs={runs} summary={summary} repo={repo} comparison={comparison} stale={stale} />
    )
  }
  const root = useRef<HTMLDivElement>(null)
  useFade(view, () => root.current?.lastElementChild)
  return (
    <div ref={root} className="fill-host tr-root">
      <div className="tr-bar">
        <p className="tr-count">{first ? 'Reading the runs' : countOf(summary, cutOff)}</p>
        {mode === 'demo' ? null : <Compare comparison={comparison} />}
        <Segmented label="Trends view" value={view} options={trendsViews(extended)} onChange={setWanted} />
      </div>
      <ExportsBanner runs={runs} repo={repo} />
      {view === 'extensions' ? (
        <div key={view} className="tr-view">
          {body()}
        </div>
      ) : (
        body()
      )}
    </div>
  )
}
