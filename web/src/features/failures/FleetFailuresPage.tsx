import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import {
  Cell,
  Chip,
  ClipLink,
  ErrorState,
  Page,
  RepoName,
  RouteLink,
  SeverityBadge,
  Skeleton,
  StatusIcon,
  Table,
  Td,
  Th,
  useFirstLoad,
} from '../../ui'
import { useFleetRuns } from '../fleet/api'
import { ClipText } from '../fleet/ClipText'
import { RepoMark } from '../fleet/RepoMark'
import { NoFollowedRepos, NothingInRange } from '../onboarding/empty'
import { failedRuns, failedAt } from './fleetDerive'
import '../run/parts.css'
import './failures.css'

const FailureRows = ({ runs }: { runs: RunSummary[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="fail-table" label="Failed runs" density="default" sticky stack>
      <thead>
        <tr>
          <Th tip="Title, workflow and run number of the failed run" className="col-main">
            Run
          </Th>
          <Th tip="The repository the run belongs to">Repository</Th>
          <Th tip="Branch the run was built from">Branch</Th>
          <Th tip="Who triggered the run">Actor</Th>
          <Th tip="When the run finished failing" num>
            Failed
          </Th>
          <Th tip="Findings of the run and the most severe one" num>
            Findings
          </Th>
        </tr>
      </thead>
      <tbody>
        {runs.map((r) => (
          <tr key={`${r.repo}-${r.id}-${r.attempt}`}>
            <Td className="col-run col-main">
              <StatusIcon status={r.status} conclusion={r.conclusion} />
              <div className="row-text">
                <ClipLink
                  className="row-title row-link"
                  tip={r.title || r.workflow}
                  to={href({
                    name: 'run',
                    repo: r.repo,
                    id: r.id,
                    attempt: r.attempt,
                    tab: 'failures',
                  })}
                >
                  {r.title || r.workflow}
                </ClipLink>
                <span className="row-meta">
                  <span className="truncate" title={r.workflow}>
                    {r.number ? `${r.workflow} #${r.number}` : r.workflow}
                  </span>
                </span>
              </div>
            </Td>
            <Td label="Repository">
              <span className="dt-name fail-repo">
                <RepoMark repo={r.repo} size="sm" />
                <RouteLink to={href({ name: 'repo', repo: r.repo, tab: 'failures' })}>
                  <RepoName repo={r.repo} />
                </RouteLink>
              </span>
            </Td>
            <Td label="Branch">
              {r.branch ? <Chip icon="branch">{r.branch}</Chip> : <span className="muted">–</span>}
            </Td>
            <Td label="Actor">
              {r.actor ? <ClipText>{r.actor}</ClipText> : <span className="muted">–</span>}
            </Td>
            <Td label="Failed" className="col-num mono muted">
              {relative(failedAt(r), now)}
            </Td>
            <Td label="Findings" className="col-num">
              {r.findings > 0 ? (
                <span className="findings">
                  <span className="mono">{r.findings}</span>
                  {r.top_severity ? <SeverityBadge severity={r.top_severity} /> : null}
                </span>
              ) : (
                <span className="muted">–</span>
              )}
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

/** Failed and timed-out runs of every followed repository in one list, newest first; the Repository and Workflow variables narrow it. */
export const FleetFailuresPage = () => {
  const { data, runs, repos, isLoading, isError, error, refetch } = useFleetRuns()
  const first = useFirstLoad(isLoading, data !== undefined)
  const failed = failedRuns(runs)
  const body = () => {
    if (repos.length === 0) return <NoFollowedRepos />
    if (first) return <Skeleton lines={8} />
    if (isError && data === undefined) return <ErrorState error={error} onRetry={() => void refetch()} />
    if (failed.length === 0)
      return (
        <NothingInRange
          title="No failures in this range"
          why="No run failed or timed out for these repositories and filters in this time range. A failure lands here as it happens."
        />
      )
    return <FailureRows runs={failed} />
  }
  return (
    <Page
      title="Failures"
      subtitle="Failed and timed-out runs across the followed repositories, newest first."
      width="wide"
    >
      <div className="page-body fill-grid">
        <Cell
          id="fleet-failures"
          size="fill"
          title="Failed runs"
          info="Failed or timed-out runs of every followed repository in the selected time range, narrowed by the Repository and Workflow filters. Open a run to read its diagnosed failures."
          meta={`${failed.length} ${failed.length === 1 ? 'run' : 'runs'}`}
          metaReserve="000 runs"
          stale={isError && data !== undefined}
        >
          {body()}
        </Cell>
      </div>
    </Page>
  )
}
