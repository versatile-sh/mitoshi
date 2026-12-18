import { runHref } from '../../app/route'
import { relative, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import { RouteLink, SeverityBadge } from '../../ui'
import { approx, plainTitle } from '../run/insight'
import { costOf, fixOf, happenedOf, matterOf } from './explain'
import { ConfidenceBadge, Facts, FixBlock } from './parts'
import { detectorNames, type Insight } from './types'

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

const day = (iso: string): string =>
  new Date(iso).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })

/** The yield of an insight as a headline and the sentence that says what it is measured over. */
export const impactOf = (i: Insight): { head: string; basis: string } => {
  if (i.perWeekS !== null && i.perWeekS > 0)
    return {
      head: `~${approx(i.perWeekS)} per week`,
      basis: `${i.perWeekUsd ? `${usd(i.perWeekUsd)} per week. ` : ''}At the rate of the last ${i.basisDays} days.`,
    }
  if (i.savingS > 0)
    return {
      head: `~${approx(i.savingS)} in ${plural(i.runs, 'run', 'runs')}`,
      basis:
        i.basisDays > 0 && i.basisDays < 1
          ? 'Less than a day was observed, too short to project a week.'
          : 'Seen in the selected range.',
    }
  return { head: 'No time estimate', basis: 'This check reports a risk, not a time you would win back.' }
}

/** One finding group as a card: what happened, the evidence, why it matters and a fix to copy. */
export const InsightItem = ({ i }: { i: Insight }) => {
  const now = useNow()
  const f = i.occurrence
  const impact = impactOf(i)
  const cost = f ? costOf(f) : null
  const fix = f ? fixOf(f, { repo: i.repo, workflow: i.workflows[0] }) : null
  const matter = f ? matterOf(f) : ''
  const title = f ? plainTitle(f) : i.title
  const link = (extra: { job?: number; step?: number }): string =>
    runHref({ repo: i.worst.repo, id: i.worst.run_id, attempt: i.worst.attempt }, extra)
  const job = f?.untrusted?.['job'] ?? f?.untrusted?.['worst_job'] ?? ''
  return (
    <li className="ins">
      <header className="ins-head">
        <SeverityBadge severity={i.severity} />
        <ConfidenceBadge
          confidence={i.confidence}
          {...(f?.rule ? { rule: f.rule } : {})}
          {...(f?.vs ? { vs: f.vs } : {})}
        />
        <span className="mono muted ins-id" title={detectorNames[i.detector] ?? ''}>
          {i.detector}
        </span>
        <span className="ins-impact">
          <strong className="mono">{impact.head}</strong>
        </span>
      </header>
      <h3 className="ins-title">{title}</h3>
      <dl className="ins-rows">
        <dt>Happened</dt>
        <dd>{f ? happenedOf(f) : i.title}</dd>
        <dt>Evidence</dt>
        <dd>
          {f ? <Facts f={f} /> : null}
          <p className="ins-seen muted">
            Seen {i.count}× in {plural(i.runs, 'run', 'runs')} of {i.workflows.join(', ')}, {day(i.firstSeen)}
            {day(i.firstSeen) === day(i.lastSeen) ? '' : ` to ${day(i.lastSeen)}`} (last{' '}
            {relative(i.lastSeen, now)}), {i.trend}.
          </p>
          <p className="ins-links">
            <RouteLink to={link({})} className="mono">
              Worst run #{i.worst.run_id}
            </RouteLink>
            {f?.job_id ? (
              <RouteLink to={link({ job: f.job_id })}>{job ? `Job ${job}` : 'Job'}</RouteLink>
            ) : null}
            {f?.job_id && f.step ? (
              <RouteLink to={link({ job: f.job_id, step: f.step })}>Step {f.step}</RouteLink>
            ) : null}
          </p>
        </dd>
        <dt>Why it matters</dt>
        <dd>
          {matter}
          {cost ? ` Each occurrence costs about ${cost.text}.` : ''} {impact.basis}
          {cost?.method ? <span className="muted"> Estimated as: {cost.method}.</span> : null}
        </dd>
        <dt>Fix</dt>
        <dd>
          {f?.action.text ? <p className="ins-fix">{f.action.text}</p> : null}
          {fix ? <FixBlock fix={fix} /> : null}
        </dd>
      </dl>
    </li>
  )
}
