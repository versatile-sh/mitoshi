import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useNow } from '../../lib/now'
import { useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { runLink } from '../../app/runLink'
import { duration } from '../../lib/format'
import { runName } from '../../lib/runName'
import type { RunSummary } from '../../model/types'
import {
  Cell,
  ClipLink,
  Delta,
  ErrorState,
  Icon,
  RouteLink,
  Skeleton,
  StatusIcon,
  Table,
  capped,
  useFirstLoad,
} from '../../ui'
import { isFailed, newestFirst } from '../fleet/derive'
import { useJobsPending } from '../fleet/useJobsPending'
import { ExtensionPanels } from '../extensions/ExtensionPanels'
import { DurationDistribution } from '../overview/DurationDistribution'
import { Age } from '../overview/Age'
import { RunLines } from '../runs/RunLines'
import { RUN_LIMIT, useRepoRuns } from '../trends/api'
import { TrendTiles } from '../trends/TrendTiles'
import { useComparison } from '../trends/useComparison'
import { bucketsFor, summarize, TREND_MIN_PCT, workflowStats } from '../trends/derive'
import { NothingInRange } from '../onboarding/empty'
import { OutcomesPanel } from '../shares/OutcomesPanel'
import '../bounded.css'

const RECENT = 7
const ATTENTION = 3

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
              <td colSpan={2}>
                <span className="dt-cell">
                  <StatusIcon status={r.status} conclusion={r.conclusion} />
                  <ClipLink className="ln-name row-link" tip={runName(r)} to={runLink(r)}>
                    {runName(r)}
                  </ClipLink>
                </span>
              </td>
              <td className="col-num mono">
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
  const jobsPending = useJobsPending(repo)
  const { mode } = useConfig()
  const now = useNow(60_000)
  const frame = useMemo(
    () => bucketsFor(runs, time, mode !== 'demo', now, runs.length >= RUN_LIMIT),
    [runs, time, mode, now],
  )
  const comparison = useComparison(repo, runs, frame.sizeMs, true)
  const s = useMemo(() => summarize(runs), [runs])
  const { rows: recent, hidden } = useMemo(() => capped(newestFirst(runs), RECENT), [runs])

  if (isError && data === undefined)
    return (
      <Cell id="repo-overview-error" title="Overview" body="list">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  return (
    <div className="scope-overview">
      <TrendTiles
        scope="repo"
        runs={runs}
        summary={s}
        frame={frame}
        loading={first}
        jobsPending={jobsPending}
        stale={isError}
        previous={comparison.state === 'ready' ? comparison.summary : null}
      />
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
      </div>
      <div className="scope-panels scope-charts">
        <DurationDistribution id="repo-duration-bands" runs={runs} loading={first} stale={isError} />
        <OutcomesPanel
          id="repo-outcomes"
          runs={runs}
          loading={first}
          stale={isError && data !== undefined}
          repo={repo}
        />
      </div>
      <ExtensionPanels on="repository" repo={repo} />
    </div>
  )
}
