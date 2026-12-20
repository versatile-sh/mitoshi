import { href } from '../../app/route'
import { duration, usd } from '../../lib/format'
import { ClipLink, Icon, SeverityBadge } from '../../ui'
import { topFindings } from './derive'
import type { PrDetail, PrFinding } from './types'

const FINDINGS_SHOWN = 6

const saving = (f: PrFinding): string | null => {
  const parts = [
    f.savings.seconds === null ? null : `saves ${duration(f.savings.seconds)}`,
    f.savings.usd === null ? null : usd(f.savings.usd),
  ].filter((p): p is string => p !== null)
  return parts.length > 0 ? parts.join(' · ') : null
}

/** Severity-ordered findings across the runs on the head commit; a finding on a job opens the run's Job graph with that job selected, the rest open its Insights. */
export const PrFindings = ({ detail }: { detail: PrDetail }) => {
  const list = topFindings(detail, FINDINGS_SHOWN)
  if (list.length === 0)
    return (
      <div className="pr-quiet-state">
        <Icon name="check" size={18} />
        <div>
          <strong>No findings reported</strong>
          <p>Open a workflow run to inspect its analysis.</p>
        </div>
      </div>
    )
  return (
    <ul className="pr-findings">
      {list.map((f) => {
        const note = saving(f)
        return (
          <li key={`${f.run_id}:${f.id}`} className="pr-finding">
            <span className="pr-finding-top">
              <SeverityBadge severity={f.severity} />
              <span className="mono muted">{f.detector}</span>
              {note ? <span className="pr-finding-save mono muted">{note}</span> : null}
            </span>
            <ClipLink
              className="pr-finding-title row-link"
              tip={f.title}
              to={href({
                name: 'run',
                repo: detail.pr.repo,
                id: f.run_id,
                attempt: f.attempt,
                ...(f.job_id === undefined ? { tab: 'insights' } : { tab: 'graph', job: f.job_id }),
              })}
            >
              {f.title}
            </ClipLink>
          </li>
        )
      })}
    </ul>
  )
}
