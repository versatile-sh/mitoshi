import { href, type RepoTab } from '../../app/route'
import { duration, relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Cell, ErrorState, Icon, Skeleton, StatusIcon, useFirstLoad } from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { recentFailures, slowestPipelines } from '../fleet/derive'
import { CanvasLink } from '../canvas/OpenCanvas'
import { NothingInRange } from '../onboarding/empty'

const LIMIT = 6

const RunLink = ({ run }: { run: RunSummary }) => (
  <a
    className="dt-name"
    href={href({ name: 'run', repo: run.repo, id: run.id, attempt: run.attempt })}
    title={run.title || run.workflow}
  >
    {run.title || run.workflow}
  </a>
)

const Owner = ({ repo, tab = 'overview' }: { repo: string; tab?: RepoTab }) => {
  const at = repo.indexOf('/')
  return (
    <a className="mono" href={href({ name: 'repo', repo, tab })} title={repo}>
      <span className="dt-owner">{repo.slice(0, at + 1)}</span>
      {repo.slice(at + 1)}
    </a>
  )
}

export const RecentFailures = () => {
  const now = useNow()
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const failures = recentFailures(runs, LIMIT)
  return (
    <Cell
      id="recent-failures"
      body="list"
      stale={isError && data !== undefined}
      title="Recent failures"
      info="The newest failed or timed-out runs in the selected range, across the followed repositories."
      scroll
      data={failures.map((r) => ({
        repo: r.repo,
        id: r.id,
        workflow: r.workflow,
        title: r.title,
        at: r.created_at,
      }))}
    >
      {first ? (
        <Skeleton lines={5} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : failures.length === 0 ? (
        <NothingInRange
          title="No failures in this range"
          why="No run failed or timed out in this time range. A failure lands here as it happens."
        />
      ) : (
        <div className="dt-wrap">
          <table className="dt">
            <thead>
              <tr>
                <th scope="col">Run</th>
                <th scope="col">Repository</th>
                <th scope="col" className="col-num">
                  When
                </th>
                <th scope="col" className="col-act">
                  <span className="visually-hidden">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {failures.map((r) => (
                <tr key={`${r.repo}/${r.id}/${r.attempt}`}>
                  <td>
                    <span className="dt-cell">
                      <StatusIcon status={r.status} conclusion={r.conclusion} />
                      <RunLink run={r} />
                    </span>
                  </td>
                  <td>
                    <Owner repo={r.repo} tab="failures" />
                  </td>
                  <td className="col-num mono">{relative(r.created_at, now)}</td>
                  <td className="col-act">
                    <CanvasLink run={r} name={r.title || r.workflow} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Cell>
  )
}

export const SlowestPipelines = () => {
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const slow = slowestPipelines(runs, LIMIT)
  return (
    <Cell
      id="slowest-pipelines"
      body="list"
      stale={isError && data !== undefined}
      title="Slowest pipelines"
      info="Workflows ranked by the median duration of their finished runs in the selected range."
      scroll
      data={slow.map((p) => ({
        repo: p.repo,
        workflow: p.workflow,
        runs: p.runs,
        p50_s: p.p50_s,
        max_s: p.max_s,
      }))}
    >
      {first ? (
        <Skeleton lines={5} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : slow.length === 0 ? (
        <NothingInRange
          title="No finished runs in this range"
          why={`${runs.length} ${runs.length === 1 ? 'run' : 'runs'} in this time range, none finished. Pipelines are ranked once a run completes.`}
        />
      ) : (
        <div className="dt-wrap">
          <table className="dt">
            <thead>
              <tr>
                <th scope="col">Pipeline</th>
                <th scope="col" className="col-num">
                  Runs
                </th>
                <th scope="col" className="col-num">
                  p50
                </th>
                <th scope="col" className="col-num">
                  Max
                </th>
              </tr>
            </thead>
            <tbody>
              {slow.map((p) => (
                <tr key={`${p.repo}/${p.workflow}`}>
                  <td>
                    <span className="dt-cell">
                      <Icon name="workflow" size={14} />
                      <a
                        className="dt-name"
                        href={href({ name: 'repo', repo: p.repo, tab: 'trends' })}
                        title={`${p.repo} ${p.workflow}`}
                      >
                        <span className="mono">
                          <span className="dt-owner">{p.repo.slice(0, p.repo.indexOf('/') + 1)}</span>
                          {p.repo.slice(p.repo.indexOf('/') + 1)}
                        </span>{' '}
                        · {p.workflow}
                      </a>
                    </span>
                  </td>
                  <td className="col-num mono">{p.runs}</td>
                  <td className="col-num mono">{duration(p.p50_s)}</td>
                  <td className="col-num mono">{duration(p.max_s)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Cell>
  )
}
