import { useMemo } from 'react'
import { timeLabel, useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { duration, pct, relative, signedPct, usd } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import {
  Cell,
  Delta,
  Empty,
  ErrorState,
  Icon,
  RouteLink,
  Skeleton,
  Stat,
  StatusIcon,
  useFirstLoad,
  type StatTone,
} from '../../ui'
import { isFailed, newestFirst } from '../fleet/derive'
import { useOverviewData } from '../overview/api'
import { RunsTable } from '../runs/RunsTable'
import { useRepoRuns } from '../trends/api'
import { CiStats } from '../trends/CiStats'
import { summarize, TREND_MIN_PCT, workflowStats } from '../trends/derive'
import '../runs/runs.css'
import { NothingInRange } from '../onboarding/empty'
import { StatGrid } from '../overview/StatGrid'

const RECENT = 12
const ATTENTION = 5

const rateTone = (rate: number | null): StatTone =>
  rate === null ? 'neutral' : rate <= 10 ? 'ok' : rate <= 30 ? 'warn' : 'danger'

const Failures = ({ runs }: { runs: RunSummary[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const failures = newestFirst(runs.filter(isFailed)).slice(0, ATTENTION)
  if (failures.length === 0) return <Empty title="No failed run in this range" />
  return (
    <ul className="scope-list">
      {failures.map((r) => (
        <li key={`${r.id}/${r.attempt}`}>
          <StatusIcon status={r.status} conclusion={r.conclusion} />
          <RouteLink
            className="scope-list-main"
            to={href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt })}
            title={r.title || r.workflow}
          >
            {r.title || r.workflow}
          </RouteLink>
          <span className="muted mono">{relative(r.created_at, now)}</span>
        </li>
      ))}
    </ul>
  )
}

const Slowest = ({ runs, repo }: { runs: RunSummary[]; repo: string }) => {
  const slow = useMemo(() => workflowStats(runs).slice(0, 3), [runs])
  if (slow.length === 0) return <Empty title="No finished run to rank yet" />
  return (
    <ul className="scope-list">
      {slow.map((w) => (
        <li key={w.workflow}>
          <Icon name="workflow" size={14} />
          <RouteLink
            className="scope-list-main"
            to={href({ name: 'repo', repo, tab: 'trends' })}
            title={w.workflow}
          >
            {w.workflow}
          </RouteLink>
          <span className="mono">{duration(w.p50)}</span>
          <Delta pct={w.trendPct} floor={TREND_MIN_PCT} steady />
        </li>
      ))}
    </ul>
  )
}

/** The repository at a glance: headline numbers of the range, the latest runs and what needs attention. */
export const OverviewTab = ({ repo }: { repo: string }) => {
  const time = useTimeRange()
  const { data, runs, isLoading, isError, error, refetch } = useRepoRuns(repo, false)
  const first = useFirstLoad(isLoading, data !== undefined)
  const overview = useOverviewData()
  const card = overview?.repos.find((r) => r.repo === repo)
  const s = useMemo(() => summarize(runs), [runs])
  const recent = useMemo(() => newestFirst(runs).slice(0, RECENT), [runs])
  const range = timeLabel(time).toLowerCase()

  if (isError && data === undefined)
    return (
      <Cell id="repo-overview-error" title="Overview" body="list">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  const trend = card?.p50_trend_pct ?? null
  return (
    <div className="scope-overview">
      <StatGrid>
        <Stat
          id="repo-runs"
          title="Runs"
          info="Workflow runs of this repository that started in the selected time range."
          value={first ? '–' : String(s.runs)}
          sub={`${s.finished} finished, ${s.failed} failed`}
        />
        <Stat
          id="repo-failure-rate"
          title="Failure rate"
          info="Failed and timed-out runs as a share of the runs that finished in the range."
          value={first ? '–' : pct(s.failureRate, 0)}
          tone={rateTone(s.failureRate)}
          sub={range}
        />
        <Stat
          id="repo-p50"
          title="Median duration"
          info="Half of the finished runs complete faster than this. The arrow is the move against the week before."
          value={first ? '–' : duration(s.p50)}
          sub={`p95 ${duration(s.p95)}`}
          {...(trend !== null && Math.abs(trend) >= 2
            ? {
                delta: {
                  text: signedPct(trend),
                  tone: trend > 0 ? ('warn' as const) : ('ok' as const),
                  dir: trend > 0 ? ('up' as const) : ('down' as const),
                },
              }
            : {})}
        />
        <Stat
          id="repo-queue"
          title="Queue time"
          info="Median wait between a run being queued and a runner picking it up."
          value={first ? '–' : duration(s.queueP50)}
          sub="p50 wait for a runner"
        />
        <Stat
          id="repo-cost"
          title="Cost"
          info="Estimated billed runner cost of the runs in the range, from list prices."
          value={first ? '–' : usd(s.costUsd)}
          sub="estimated, list price"
        />
        <CiStats runs={runs} loading={first} idPrefix="repo" stale={isError && data !== undefined} />
      </StatGrid>
      <div className="scope-panels">
        <Cell
          id="repo-recent"
          body="list"
          stale={isError && data !== undefined}
          title="Recent runs"
          info="The newest runs of this repository in the selected range."
          meta={first ? undefined : `${recent.length} of ${runs.length}`}
          actions={<RouteLink to={href({ name: 'repo', repo, tab: 'pipelines' })}>All pipelines</RouteLink>}
          scroll
          data={recent}
        >
          {first ? (
            <Skeleton lines={6} />
          ) : recent.length === 0 ? (
            <NothingInRange
              title="No runs in this range"
              why="Runs appear here as soon as a workflow starts inside the selected time range."
            />
          ) : (
            <RunsTable runs={recent} />
          )}
        </Cell>
        <Cell
          id="repo-attention"
          body="list"
          stale={isError && data !== undefined}
          title="Needs attention"
          info="The newest failures and the slowest workflows of the range."
          scroll
          data={{ failures: runs.filter(isFailed).length, slowest: workflowStats(runs).slice(0, 3) }}
        >
          {first ? (
            <Skeleton lines={6} />
          ) : (
            <div className="scope-attention">
              <h3 className="scope-h">
                Failures <RouteLink to={href({ name: 'repo', repo, tab: 'failures' })}>Diagnose</RouteLink>
              </h3>
              <Failures runs={runs} />
              <h3 className="scope-h">
                Slowest workflows{' '}
                <RouteLink to={href({ name: 'repo', repo, tab: 'trends' })}>Trends</RouteLink>
              </h3>
              <Slowest runs={runs} repo={repo} />
            </div>
          )}
        </Cell>
      </div>
    </div>
  )
}
