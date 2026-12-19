import { useMemo } from 'react'
import { timeLabel, useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { duration, pct, signedPct, usd } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import {
  Cell,
  ClipLink,
  Delta,
  ErrorState,
  Icon,
  RouteLink,
  Skeleton,
  Stat,
  StatGrid,
  StatusIcon,
  Table,
  capped,
  useFirstLoad,
  type StatTone,
} from '../../ui'
import { isFailed, newestFirst } from '../fleet/derive'
import { useOverviewData } from '../overview/api'
import { Age } from '../overview/Age'
import { RunLines } from '../runs/RunLines'
import { useRepoRuns } from '../trends/api'
import { CiStats } from '../trends/CiStats'
import { summarize, TREND_MIN_PCT, workflowStats } from '../trends/derive'
import { NothingInRange } from '../onboarding/empty'
import { OutcomesPanel } from '../shares/OutcomesPanel'
import '../bounded.css'

const RECENT = 7
const ATTENTION = 3

const rateTone = (rate: number | null): StatTone =>
  rate === null ? 'neutral' : rate <= 10 ? 'ok' : rate <= 30 ? 'warn' : 'danger'

const Attention = ({ runs, repo }: { runs: RunSummary[]; repo: string }) => {
  const failures = useMemo(() => newestFirst(runs.filter(isFailed)).slice(0, ATTENTION), [runs])
  const slow = useMemo(() => workflowStats(runs).slice(0, ATTENTION), [runs])
  return (
    <Table className="ln-table" label="Needs attention">
      <colgroup>
        <col />
        <col className="ln-col-time" />
        <col className="ln-col-move" />
      </colgroup>
      <tbody>
        <tr className="dt-group">
          <td colSpan={3}>
            <span className="ln-group">
              Failures
              <RouteLink to={href({ name: 'repo', repo, tab: 'failures' })}>Diagnose</RouteLink>
            </span>
          </td>
        </tr>
        {failures.length === 0 ? (
          <tr>
            <td colSpan={3} className="muted">
              No failed run in this range
            </td>
          </tr>
        ) : (
          failures.map((r) => (
            <tr key={`${r.id}/${r.attempt}`}>
              <td>
                <span className="dt-cell">
                  <StatusIcon status={r.status} conclusion={r.conclusion} />
                  <ClipLink
                    className="ln-name row-link"
                    tip={r.title || r.workflow}
                    to={href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt })}
                  >
                    {r.title || r.workflow}
                  </ClipLink>
                </span>
              </td>
              <td className="col-num mono" colSpan={2}>
                <Age at={r.created_at} />
              </td>
            </tr>
          ))
        )}
        <tr className="dt-group">
          <td colSpan={3}>
            <span className="ln-group">
              Slowest workflows
              <RouteLink to={href({ name: 'repo', repo, tab: 'trends' })}>Trends</RouteLink>
            </span>
          </td>
        </tr>
        {slow.length === 0 ? (
          <tr>
            <td colSpan={3} className="muted">
              No finished run to rank yet
            </td>
          </tr>
        ) : (
          slow.map((w) => (
            <tr key={w.workflow}>
              <td>
                <span className="dt-cell">
                  <Icon name="workflow" size={14} />
                  <ClipLink
                    className="ln-name row-link"
                    tip={w.workflow}
                    to={href({ name: 'repo', repo, tab: 'trends' })}
                  >
                    {w.workflow}
                  </ClipLink>
                </span>
              </td>
              <td className="col-num mono">{duration(w.p50)}</td>
              <td className="col-num">
                <Delta pct={w.trendPct} floor={TREND_MIN_PCT} steady />
              </td>
            </tr>
          ))
        )}
      </tbody>
    </Table>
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
  const { rows: recent, hidden } = useMemo(() => capped(newestFirst(runs), RECENT), [runs])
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
          size="m"
          meta={first ? undefined : `${recent.length} of ${runs.length}`}
          {...(hidden > 0
            ? { seeAll: { to: href({ name: 'repo', repo, tab: 'runs' }), label: 'All runs' } }
            : {})}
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
            <RunLines runs={recent} label="Recent runs" />
          )}
        </Cell>
        <Cell
          id="repo-attention"
          body="list"
          stale={isError && data !== undefined}
          title="Needs attention"
          info="The newest failures and the slowest workflows of the range."
          size="m"
          data={{ failures: runs.filter(isFailed).length, slowest: workflowStats(runs).slice(0, 3) }}
        >
          {first ? <Skeleton lines={6} /> : <Attention runs={runs} repo={repo} />}
        </Cell>
        <OutcomesPanel
          id="repo-outcomes"
          runs={runs}
          loading={first}
          stale={isError && data !== undefined}
          repo={repo}
        />
      </div>
    </div>
  )
}
