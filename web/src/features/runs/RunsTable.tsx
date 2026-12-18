import { href } from '../../app/route'
import { duration, relative, signedPct } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunSummary, Trend } from '../../model/types'
import { Icon, Meter, SeverityBadge, StatusIcon, Tip } from '../../ui'

const TrendDelta = ({ trend }: { trend?: Trend | undefined }) => {
  if (!trend || trend.verdict === 'unknown' || trend.verdict === 'same') return null
  const worse = trend.verdict === 'worse'
  return (
    <span className={worse ? 'delta is-worse' : 'delta is-better'}>
      <Icon name={worse ? 'arrow-up' : 'arrow-down'} size={12} />
      {signedPct(trend.delta_pct)}
    </span>
  )
}

const head = (label: string, tip: string, className?: string) => (
  <th scope="col" className={className}>
    <Tip tip={tip}>{label}</Tip>
  </th>
)

export const RunsTable = ({ runs }: { runs: RunSummary[] }) => {
  const now = useNow()
  return (
    <div className="table-wrap">
      <table className="runs-table">
        <thead>
          <tr>
            {head('Run', 'Title, workflow, branch and event of the run')}
            {head('Started', 'When the run was created', 'col-num')}
            {head(
              'Duration',
              'Wall time so far, and the change against the median of earlier runs of the same workflow',
              'col-num',
            )}
            {head('Jobs', 'Jobs finished out of all jobs of this attempt', 'col-jobs')}
            {head('Findings', 'Number of findings and the most severe one', 'col-findings')}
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
                    <a
                      className="run-title"
                      href={href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt })}
                    >
                      {r.title || r.workflow}
                    </a>
                    <span className="run-meta">
                      <span>{r.workflow}</span>
                      {r.branch ? (
                        <span className="chip">
                          <Icon name="branch" size={12} />
                          {r.branch}
                        </span>
                      ) : null}
                      {r.event ? <span>{r.event}</span> : null}
                      <span className="mono">#{r.id}</span>
                    </span>
                  </div>
                </td>
                <td className="col-num mono muted">{relative(r.created_at, now)}</td>
                <td className="col-num mono">
                  <span className="dur">{duration(elapsed)}</span>
                  <TrendDelta trend={r.trend} />
                </td>
                <td className="col-jobs">
                  <span className="jobs">
                    <Meter
                      label={`${r.jobs_done} of ${r.jobs_total} jobs done`}
                      value={r.jobs_total ? (100 * r.jobs_done) / r.jobs_total : 0}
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
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
