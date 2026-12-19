import { useAppDispatch } from '../../app/hooks'
import { href, type RepoTab } from '../../app/route'
import { setRunFilter } from '../../app/uiSlice'
import { duration, plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import {
  Cell,
  ClipLink,
  ErrorState,
  Icon,
  RepoName,
  RouteLink,
  Skeleton,
  Table,
  Td,
  Th,
  useFirstLoad,
} from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { recentFailures, slowestWorkflows } from '../fleet/derive'
import { NothingInRange } from '../onboarding/empty'
import { FLEET_KEY } from '../runs/filter'
import { Age } from './Age'

const LIMIT = 6

const RunLink = ({ run }: { run: RunSummary }) => (
  <ClipLink
    className="hm-name row-link"
    tip={run.title || run.workflow}
    to={href({ name: 'run', repo: run.repo, id: run.id, attempt: run.attempt })}
  >
    {run.title || run.workflow}
  </ClipLink>
)

const Owner = ({ repo, tab = 'overview' }: { repo: string; tab?: RepoTab }) => (
  <ClipLink className="hm-quiet" tip={repo} to={href({ name: 'repo', repo, tab })}>
    <RepoName repo={repo} />
  </ClipLink>
)

export const RecentFailures = () => {
  const dispatch = useAppDispatch()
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
      actions={
        <RouteLink
          to={href({ name: 'runs' })}
          onNavigate={() => dispatch(setRunFilter({ repo: FLEET_KEY, status: 'failed' }))}
        >
          All failures
        </RouteLink>
      }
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
        <Table className="hm-table" label="Recent failures">
          <thead>
            <tr>
              <Th>Run</Th>
              <Th className="hm-w-repo">Repository</Th>
              <Th num className="hm-w-age">
                When
              </Th>
            </tr>
          </thead>
          <tbody>
            {failures.map((r) => (
              <tr key={`${r.repo}/${r.id}/${r.attempt}`}>
                <Td label="Run">
                  <RunLink run={r} />
                </Td>
                <Td label="Repository">
                  <Owner repo={r.repo} tab="failures" />
                </Td>
                <Td label="When" className="col-num mono">
                  <Age at={r.created_at} />
                </Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}

export const SlowestWorkflows = () => {
  const { data, runs, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const slow = slowestWorkflows(runs, LIMIT)
  return (
    <Cell
      id="slowest-workflows"
      body="list"
      stale={isError && data !== undefined}
      title="Slowest workflows"
      info="Workflows ranked by the median duration of their finished runs in the selected range."
      actions={<RouteLink to={href({ name: 'runs' })}>All runs</RouteLink>}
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
          why={`${plural(runs.length, 'run')} in this time range, none finished. Workflows are ranked once a run completes.`}
        />
      ) : (
        <Table className="hm-table" label="Slowest workflows">
          <thead>
            <tr>
              <Th>Workflow</Th>
              <Th num className="hm-w-count hm-opt">
                Runs
              </Th>
              <Th num className="hm-w-time">
                p50
              </Th>
              <Th num className="hm-w-time">
                Max
              </Th>
            </tr>
          </thead>
          <tbody>
            {slow.map((p) => (
              <tr key={`${p.repo}/${p.workflow}`}>
                <Td label="Workflow">
                  <span className="dt-cell">
                    <Icon name="workflow" size={14} />
                    <ClipLink
                      className="hm-name row-link"
                      tip={`${p.repo} · ${p.workflow}`}
                      to={href({ name: 'repo', repo: p.repo, tab: 'trends' })}
                    >
                      <RepoName repo={p.repo} /> · {p.workflow}
                    </ClipLink>
                  </span>
                </Td>
                <Td label="Runs" className="col-num mono hm-opt">
                  {p.runs}
                </Td>
                <Td label="p50" className="col-num mono">
                  {duration(p.p50_s)}
                </Td>
                <Td label="Max" className="col-num mono">
                  {duration(p.max_s)}
                </Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}
