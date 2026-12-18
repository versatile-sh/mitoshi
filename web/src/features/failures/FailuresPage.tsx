import { useMemo } from 'react'
import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Cell, Empty, ErrorState, Page, Skeleton, StatusIcon } from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { recentFailures } from '../fleet/derive'
import { RunsTable } from '../runs/RunsTable'
import '../runs/runs.css'
import './failures.css'

const LIMIT = 20

export const FailuresPage = () => {
  const { runs, isLoading, isError, error, refetch } = useFleetRuns()
  const now = useNow()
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
          info="Groups failures by cause and suggests the fix. It is a slot for the diagnosis feature of the server."
          data={failures.map((r) => ({ repo: r.repo, run: r.id, workflow: r.workflow }))}
        >
          <div className="failures-diagnosis">
            <Empty title="Diagnosis is not enabled">
              Failure diagnosis groups failures by cause and suggests the fix; it appears here when your
              server enables it.
            </Empty>
            {failures.length > 0 ? (
              <ul className="failures-list" aria-label="Failing runs">
                {failures.slice(0, 8).map((r) => (
                  <li key={`${r.repo}#${r.id}#${r.attempt}`}>
                    <a
                      className="failures-link"
                      href={href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt })}
                      title={r.title || r.workflow}
                    >
                      <StatusIcon status={r.status} conclusion={r.conclusion} />
                      <span className="failures-name">{r.title || r.workflow}</span>
                      <span className="mono muted">{relative(r.created_at, now)}</span>
                    </a>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
        </Cell>
      </div>
    </Page>
  )
}
