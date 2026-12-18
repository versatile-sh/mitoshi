import { useMemo } from 'react'
import { href } from '../../app/route'
import { Badge, Cell, Empty, ErrorState, Page, Skeleton } from '../../ui'
import { kindLabel } from '../diagnosis/derive'
import { useFleetRuns } from '../fleet/api'
import { recentFailures } from '../fleet/derive'
import { RunsTable } from '../runs/RunsTable'
import { useFailureDiagnosis } from './api'
import { groupCauses } from './derive'
import '../runs/runs.css'
import './failures.css'

const LIMIT = 20

export const FailuresPage = () => {
  const { runs, isLoading, isError, error, refetch } = useFleetRuns()
  const diagnosis = useFailureDiagnosis()
  const causes = useMemo(() => groupCauses(diagnosis.results), [diagnosis.results])
  const failures = useMemo(() => recentFailures(runs, LIMIT), [runs])
  const failedTotal = useMemo(() => recentFailures(runs, runs.length).length, [runs])
  const repos = new Set(failures.map((f) => f.repo)).size
  const subtitle = isLoading
    ? 'Reading the latest runs.'
    : failedTotal === 0
      ? 'No failed run in the selected repositories and time range.'
      : `${failedTotal} failed ${failedTotal === 1 ? 'run' : 'runs'} in ${repos} ${repos === 1 ? 'repository' : 'repositories'}${failedTotal > LIMIT ? `, the ${LIMIT} most recent shown` : ''}.`

  return (
    <Page title="Failures" subtitle={subtitle} width="full">
      <div className="failures-body">
        <Cell
          id="failures-recent"
          span="wide"
          title="Recent failures"
          info="Runs that failed or timed out, newest first, for the repositories, workflows and time range selected above."
          meta={isLoading ? undefined : `${failures.length} of ${failedTotal}`}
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
          {isError ? (
            <ErrorState error={error} onRetry={() => void refetch()} />
          ) : isLoading ? (
            <Skeleton lines={8} />
          ) : failures.length === 0 ? (
            <Empty title="No failures">Failed and timed out runs appear here as they happen.</Empty>
          ) : (
            <RunsTable runs={failures} />
          )}
        </Cell>
        <Cell
          id="failures-diagnosis"
          title="Diagnosis"
          info="The causes found in the logs of the most recent failing runs, grouped by kind and title. A cause that repeats across runs comes first."
          meta={diagnosis.isLoading || diagnosis.runs === 0 ? undefined : `from ${diagnosis.runs} runs`}
          data={causes.map((c) => ({
            kind: c.kind,
            title: c.title,
            occurrences: c.occurrences,
            runs: c.runs.map((r) => r.id),
            flaky: c.flaky,
          }))}
        >
          {diagnosis.isError ? (
            <Empty title="Diagnosis unavailable">The server could not diagnose the failing runs.</Empty>
          ) : diagnosis.isLoading ? (
            <Skeleton lines={4} />
          ) : causes.length === 0 ? (
            <Empty title="No cause found">
              {diagnosis.runs === 0
                ? 'Failing runs are diagnosed here as they happen.'
                : 'The logs of the failing runs did not name a cause.'}
            </Empty>
          ) : (
            <ul className="failures-list" aria-label="Failure causes">
              {causes.map((c) => (
                <li key={`${c.kind}#${c.title}`} className="failures-cause">
                  <span className="failures-cause-head">
                    <Badge tone={c.flaky ? 'warn' : 'danger'}>{c.flaky ? 'flaky' : kindLabel[c.kind]}</Badge>
                    <span className="failures-name" title={c.title}>
                      {c.title}
                    </span>
                    <span className="mono muted">
                      {c.runs.length} {c.runs.length === 1 ? 'run' : 'runs'}
                    </span>
                  </span>
                  {c.hint ? <span className="failures-hint muted">{c.hint}</span> : null}
                  <span className="failures-runs">
                    {c.runs.slice(0, 4).map((r) => (
                      <a
                        key={r.id}
                        className="mono"
                        href={href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt })}
                      >
                        #{r.id}
                      </a>
                    ))}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </Cell>
      </div>
    </Page>
  )
}
