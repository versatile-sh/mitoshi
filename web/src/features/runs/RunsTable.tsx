import { href } from '../../app/route'
import { duration, relative } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Chip, Delta, Meter, RouteLink, SeverityBadge, StatusIcon, Table, Th } from '../../ui'
import { CanvasLink } from '../canvas/CanvasLink'

export const RunsTable = ({ runs }: { runs: RunSummary[] }) => {
  const now = useNow(runs.some((r) => r.status !== 'completed') ? 1000 : RELATIVE_TICK_MS)
  return (
    <Table className="runs-table" density="roomy" sticky>
      <thead>
        <tr>
          <Th tip="Title, workflow, branch and event of the run">Run</Th>
          <Th tip="When the run was created" num className="col-started">
            Started
          </Th>
          <Th
            tip="Wall time so far, and the change against the median of earlier runs of the same workflow"
            num
          >
            Duration
          </Th>
          <Th tip="Jobs finished out of all jobs of this attempt" className="col-jobs">
            Jobs
          </Th>
          <Th
            tip="Findings and the most severe one. A run is analysed when you open it, so a dash can also mean not analysed yet."
            className="col-findings"
          >
            Findings
          </Th>
          <th scope="col" className="col-act">
            <span className="visually-hidden">Actions</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {runs.map((r) => {
          const running = r.status !== 'completed'
          const elapsed = running
            ? Math.max(r.duration_s, (now - Date.parse(r.created_at)) / 1000)
            : r.duration_s
          return (
            <tr key={`${r.id}-${r.attempt}`} className={running ? 'is-running' : undefined}>
              <td className="col-run">
                <StatusIcon status={r.status} conclusion={r.conclusion} />
                <div className="run-text">
                  <RouteLink
                    className="run-title row-link"
                    to={href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt })}
                  >
                    {r.title || r.workflow}
                  </RouteLink>
                  <span className="run-meta">
                    <span>{r.workflow}</span>
                    {r.branch ? <Chip icon="branch">{r.branch}</Chip> : null}
                    {r.event ? <span>{r.event}</span> : null}
                    <span className="mono">#{r.id}</span>
                  </span>
                </div>
              </td>
              <td className="col-num col-started mono muted">{relative(r.created_at, now)}</td>
              <td className="col-num mono">
                <span className="dur">{duration(elapsed)}</span>
                {r.trend && (r.trend.verdict === 'worse' || r.trend.verdict === 'better') ? (
                  <Delta pct={r.trend.delta_pct} verdict={r.trend.verdict} />
                ) : null}
              </td>
              <td className="col-jobs">
                {r.jobs_total > 0 ? (
                  <span className="run-jobs">
                    <Meter
                      label={`${r.jobs_done} of ${r.jobs_total} jobs done`}
                      value={(100 * r.jobs_done) / r.jobs_total}
                      tone={
                        running
                          ? 'accent'
                          : r.conclusion === 'success'
                            ? 'ok'
                            : r.conclusion === 'failure'
                              ? 'danger'
                              : 'neutral'
                      }
                    />
                    <span className="mono muted">
                      {r.jobs_done}/{r.jobs_total}
                    </span>
                  </span>
                ) : (
                  <span className="muted run-jobs-none">–</span>
                )}
              </td>
              <td className="col-findings">
                {r.findings > 0 && r.top_severity ? (
                  <span className="findings">
                    <span className="mono">{r.findings}</span>
                    <SeverityBadge severity={r.top_severity} />
                  </span>
                ) : (
                  <span className="muted">–</span>
                )}
              </td>
              <td className="col-act">
                <CanvasLink run={r} name={r.title || r.workflow} />
              </td>
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}
