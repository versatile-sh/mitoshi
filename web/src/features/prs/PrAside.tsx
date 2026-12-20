import { href } from '../../app/route'
import { duration, usd } from '../../lib/format'
import { Badge, ClipLink, Icon, LinkButton, SeverityBadge, StatusIcon } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { failingChecks, topFindings } from './derive'
import type { PrDetail, PrFinding } from './types'

const FINDINGS_SHOWN = 6

const saving = (f: PrFinding): string | null => {
  const parts = [
    f.savings.seconds === null ? null : `saves ${duration(f.savings.seconds)}`,
    f.savings.usd === null ? null : usd(f.savings.usd),
  ].filter((p): p is string => p !== null)
  return parts.length > 0 ? parts.join(' · ') : null
}

/** Severity-ordered findings across the runs on the head commit. */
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
                ...(f.job_id === undefined ? {} : { job: f.job_id }),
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

/** Failing checks by name, with the way into the failure diagnosis. */
export const PrFailing = ({ detail }: { detail: PrDetail }) => {
  const failing = failingChecks(detail)
  const attempts = new Map(detail.runs.map((r) => [r.id, r.attempt]))
  return (
    <div className="pr-failing">
      {failing.length === 0 ? (
        <div className="pr-quiet-state">
          <Icon name={detail.pr.checks.total > 0 ? 'check' : 'clock'} size={18} />
          <div>
            <strong>{detail.pr.checks.total > 0 ? 'No failing checks' : 'No checks reported'}</strong>
            <p>
              {detail.pr.checks.total > 0
                ? `${detail.pr.checks.success} passed · ${detail.pr.checks.running + detail.pr.checks.queued} pending`
                : 'Checks appear when the provider reports them.'}
            </p>
          </div>
        </div>
      ) : (
        <ul className="pr-failing-list">
          {failing.map((c) => (
            <li key={c.id} className="pr-failing-row">
              <StatusIcon status={c.status} conclusion={c.conclusion} />
              {c.run_id === undefined ? (
                <ClipText className="pr-failing-name">{c.name}</ClipText>
              ) : (
                <ClipLink
                  className="pr-failing-name row-link"
                  tip={c.name}
                  to={href({
                    name: 'run',
                    repo: detail.pr.repo,
                    id: c.run_id,
                    attempt: attempts.get(c.run_id) ?? 0,
                    ...(c.job_id === undefined ? {} : { job: c.job_id }),
                  })}
                >
                  {c.name}
                </ClipLink>
              )}
              {c.required ? <Badge tone="info">required</Badge> : null}
            </li>
          ))}
        </ul>
      )}
      {failing.length > 0 ? (
        <LinkButton href={href({ name: 'repo', repo: detail.pr.repo, tab: 'failures' })} icon="arrow-right">
          Diagnose failures
        </LinkButton>
      ) : null}
    </div>
  )
}
