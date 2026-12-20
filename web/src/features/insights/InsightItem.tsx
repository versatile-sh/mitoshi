import { useId, useState } from 'react'
import { runHref } from '../../app/route'
import { approx, plural, relative, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import { runIdLabel } from '../../lib/runName'
import { Collapse, CopyButton, Icon, RouteLink, SeverityBadge, Tooltip } from '../../ui'
import { plainTitle } from '../run/insight'
import { insightMarkdown, pageBase } from './copy'
import { costOf, fixOf, happenedOf, matterOf } from './explain'
import { ConfidenceBadge, Facts, FixBlock } from './parts'
import { detectorNames, type Insight } from './types'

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
      head: `~${approx(i.savingS)} in ${plural(i.runs, 'run')}`,
      basis:
        i.basisDays > 0 && i.basisDays < 1
          ? 'Less than a day was observed, too short to project a week.'
          : 'Seen in the selected range.',
    }
  return { head: 'No time estimate', basis: 'This check reports a risk, not a time you would win back.' }
}

/** One finding group as a one-line row (severity, detector, title, yield) that opens to what happened, the evidence, why it matters and a fix to copy. */
export const InsightItem = ({ i, defaultOpen = false }: { i: Insight; defaultOpen?: boolean }) => {
  const now = useNow()
  const [open, setOpen] = useState(defaultOpen)
  const bodyId = useId()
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
      <h3 className="ins-title">
        <Tooltip
          title={
            <span className="ins-tip">
              <span>{title}</span>
              <span className="ins-tip-meta">
                {i.detector} {detectorNames[i.detector] ?? ''}
              </span>
            </span>
          }
        >
          {(bind) => (
            <button
              type="button"
              {...bind}
              className="ins-toggle"
              aria-expanded={open}
              aria-controls={bodyId}
              onClick={() => setOpen((o) => !o)}
            >
              <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
              <SeverityBadge severity={i.severity} />
              <span className="ins-id mono muted">{i.detector}</span>
              <span className="ins-name clip">{title}</span>
            </button>
          )}
        </Tooltip>
        <CopyButton
          text={() => insightMarkdown(i, { base: pageBase() })}
          subject={`${i.detector} insight for AI`}
          label="Copy for AI"
          className="ins-copy"
        />
        <span className="ins-impact mono" onClick={() => setOpen((o) => !o)}>
          {impact.head}
        </span>
      </h3>
      <Collapse open={open} id={bodyId}>
        <div className="ins-body">
          <p className="ins-tags">
            <ConfidenceBadge
              confidence={i.confidence}
              {...(f?.rule ? { rule: f.rule } : {})}
              {...(f?.vs ? { vs: f.vs } : {})}
            />
            <span className="muted">{detectorNames[i.detector] ?? ''}</span>
          </p>
          <dl className="ins-rows">
            <dt>Happened</dt>
            <dd>{f ? happenedOf(f) : i.title}</dd>
            <dt>Evidence</dt>
            <dd>
              {f ? <Facts f={f} /> : null}
              <p className="ins-seen muted">
                Seen {i.count}× in {plural(i.runs, 'run')} of {i.workflows.join(', ')}, {day(i.firstSeen)}
                {day(i.firstSeen) === day(i.lastSeen) ? '' : ` to ${day(i.lastSeen)}`} (last{' '}
                {relative(i.lastSeen, now)}), {i.trend}.
              </p>
              <p className="ins-links">
                <RouteLink to={link({})} className="mono">
                  Worst run {runIdLabel(i.worst.run_id)}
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
            {f?.action.text || fix ? (
              <>
                <dt>Fix</dt>
                <dd>
                  {f?.action.text ? <p className="ins-fix">{f.action.text}</p> : null}
                  {fix ? <FixBlock fix={fix} /> : null}
                </dd>
              </>
            ) : null}
          </dl>
        </div>
      </Collapse>
    </li>
  )
}
