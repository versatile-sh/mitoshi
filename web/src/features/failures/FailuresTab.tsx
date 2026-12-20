import { useMemo } from 'react'
import { plural } from '../../lib/format'
import { runIdLabel } from '../../lib/runName'
import { runLink } from '../../app/runLink'
import {
  Badge,
  Cell,
  Donut,
  DonutSkeleton,
  ErrorState,
  Meter,
  Skeleton,
  useFirstLoad,
  RouteLink,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { kindLabel } from '../diagnosis/derive'
import { useFleetRuns } from '../fleet/api'
import { recentFailures } from '../fleet/derive'
import { RunLines } from '../runs/RunLines'
import { useFailureDiagnosis } from './api'
import { causeShares, groupCauses } from './derive'
import './failures.css'
import { GuidedEmpty, docsAction, routeAction } from '../onboarding/empty'

const LIMIT = 20

/** Failed runs of the open repository and the causes found in their logs. */
export function FailuresTab() {
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const diagnosis = useFailureDiagnosis()
  const causes = useMemo(() => groupCauses(diagnosis.results), [diagnosis.results])
  const shares = useMemo(() => causeShares(causes), [causes])
  const failures = useMemo(() => recentFailures(runs, LIMIT), [runs])
  const firstDiagnosis = useFirstLoad(diagnosis.isLoading, causes.length > 0 || diagnosis.runs > 0)
  const failedTotal = useMemo(() => recentFailures(runs, runs.length).length, [runs])

  const completed = runs.filter((run) => run.status === 'completed').length
  const failureRate = completed > 0 ? (100 * failedTotal) / completed : 0

  return (
    <div className="failures-body fill-grid">
      <Cell
        id="failures-recent"
        size="fill"
        body="list"
        stale={isError && data !== undefined}
        scroll
        title="Recent failures"
        info="Runs that failed or timed out, newest first, for the repositories, workflows and time range selected above."
        meta={first ? undefined : `${plural(failedTotal, 'failure')} · ${plural(completed, 'completed run')}`}
        metaReserve="00 of 00"
        data={failures.map((r) => ({
          repo: r.repo,
          run: r.id,
          workflow: r.workflow,
          branch: r.branch,
          conclusion: r.conclusion,
          created_at: r.created_at,
          findings: r.findings,
        }))}
      >
        {isError && data === undefined ? (
          <ErrorState error={error} onRetry={() => void refetch()} />
        ) : first ? (
          <Skeleton lines={LIMIT} />
        ) : failures.length === 0 ? (
          <GuidedEmpty
            title={completed > 0 ? 'No failed runs in this range' : 'No completed runs in this range'}
            why={
              completed > 0
                ? `${plural(completed, 'completed run')} checked for failures and timeouts.`
                : 'Failures appear after runs finish. Open the overview to check current activity.'
            }
            action={routeAction({ name: 'overview' }, 'Open the overview')}
          />
        ) : (
          <>
            <div className="failures-summary">
              <Badge tone="danger">{failureRate.toFixed(0)}% failed</Badge>
              <span className="muted">
                {failedTotal} of {plural(completed, 'completed run')} in the selected range
              </span>
              <Meter
                value={failureRate}
                tone="danger"
                label="Share of completed runs that failed or timed out"
              />
            </div>
            <RunLines runs={failures} label="Recent failures" status={false} />
          </>
        )}
      </Cell>
      <Cell
        id="failures-diagnosis"
        size="fill"
        body="list"
        stale={diagnosis.isError && causes.length > 0}
        scroll
        title="Diagnosis"
        info="The causes found in the logs of the most recent failing runs, grouped by kind and title. A cause that repeats across runs comes first."
        meta={diagnosis.isLoading || diagnosis.runs === 0 ? undefined : `from ${diagnosis.runs} runs`}
        metaReserve={diagnosis.isLoading ? 'from 00 runs' : undefined}
        data={causes.map((c) => ({
          kind: c.kind,
          title: c.title,
          occurrences: c.occurrences,
          runs: c.runs.map((r) => r.id),
          flaky: c.flaky,
        }))}
      >
        {diagnosis.isError && causes.length === 0 ? (
          <GuidedEmpty
            title="Diagnosis unavailable"
            why="The server could not diagnose the failing runs."
            action={docsAction('DIAGNOSIS.md', 'Read how failures are diagnosed')}
          />
        ) : firstDiagnosis ? (
          <>
            <DonutSkeleton />
            <Skeleton lines={3} />
          </>
        ) : causes.length === 0 ? (
          <GuidedEmpty
            title="No cause found"
            why={
              diagnosis.runs === 0
                ? 'Failing runs are diagnosed here as they happen.'
                : 'The logs of the failing runs did not name a cause.'
            }
            action={docsAction('DIAGNOSIS.md', 'Read how failures are diagnosed')}
          />
        ) : (
          <>
            <Donut data={shares} label="Failure causes by kind" unit="failures" />
            <ul className="failures-list fill-grid" aria-label="Failure causes">
              {causes.map((c) => (
                <li key={`${c.kind}#${c.title}`} className="failures-cause">
                  <span className="failures-cause-head">
                    <Badge tone={c.flaky ? 'warn' : 'danger'}>{c.flaky ? 'flaky' : kindLabel[c.kind]}</Badge>
                    <ClipText className="failures-name">{c.title}</ClipText>
                    <span className="mono muted">{plural(c.runs.length, 'run')}</span>
                  </span>
                  {c.hint ? <ClipText className="failures-hint muted">{c.hint}</ClipText> : null}
                  <span className="failures-runs">
                    {c.runs.slice(0, 4).map((r) => (
                      <RouteLink
                        key={r.id}
                        className="mono"
                        to={runLink({ ...r, status: 'completed', conclusion: 'failure' })}
                      >
                        {runIdLabel(r.id)}
                      </RouteLink>
                    ))}
                  </span>
                </li>
              ))}
            </ul>
          </>
        )}
      </Cell>
    </div>
  )
}
