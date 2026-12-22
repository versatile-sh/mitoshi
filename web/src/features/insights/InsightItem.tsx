import { useId, useState, type ReactNode } from 'react'
import { runHref } from '../../app/route'
import { duration, plural, usd } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { Finding } from '../../model/types'
import { Badge, Collapse, CopyButton, Icon, RepoName, RouteLink, SeverityBadge, Tooltip } from '../../ui'
import { ago } from '../fleet/ago'
import { detailsOf } from '../run/insight'
import { insightMarkdown, pageBase } from './copy'
import { costOf, fixOf, happenedOf, matterOf, readable, titleOf } from './explain'
import { Confidence, FixBlock } from './parts'
import { detectorNames, type Insight } from './types'
import '../fleet/openRow.css'

type Impact = { value: string; unit: string; basis: string }

/** The yield of an insight as a figure with its unit, and the sentence that says what it is measured over. */
export const impactOf = (i: Insight): Impact => {
  if (i.perWeekS !== null && i.perWeekS > 0)
    return {
      value: duration(i.perWeekS),
      unit: 'a week',
      basis: `That is ${duration(i.perWeekS)}${i.perWeekUsd ? ` and ${usd(i.perWeekUsd)}` : ''} a week at the rate of the last ${i.basisDays > 1 ? `${i.basisDays} days` : 'day'}.`,
    }
  if (i.savingS > 0)
    return {
      value: duration(i.savingS),
      unit: `in ${plural(i.runs, 'run')}`,
      basis:
        i.basisDays > 0 && i.basisDays < 1
          ? 'Less than a day was observed, too short to tell a week.'
          : 'Seen in the selected range.',
    }
  return {
    value: '',
    unit: 'No estimate',
    basis: 'This check reports a risk, not a time you would win back.',
  }
}

const list = new Intl.ListFormat('en', { style: 'long', type: 'conjunction' })

const seenOf = (i: Insight, now: number): string => {
  const where = list.format(i.workflows)
  if (i.count <= 1) return `Once, ${ago(i.lastSeen, now)}, in ${where}`
  return `${i.count} times in ${plural(i.runs, 'run')} of ${where}. First ${ago(i.firstSeen, now)}, last ${ago(i.lastSeen, now)}`
}

const factName = (detector: string, key: string, label: string): string =>
  key === 'mean_s' && detector !== 'PAR001' ? 'Average' : label

const Fact = ({ name, children }: { name: string; children: ReactNode }) => (
  <div className="open-fact">
    <dt>{name}</dt>
    <dd>{children}</dd>
  </div>
)

const said = (f: Finding | null, ...keys: string[]): string =>
  keys.map((k) => f?.untrusted?.[k]).find(Boolean) ?? ''

const Body = ({ i }: { i: Insight }) => {
  const now = useNow()
  const f = i.occurrence
  const cost = f ? costOf(f) : null
  const fix = f ? fixOf(f, { repo: i.repo, workflow: i.workflows[0] }) : null
  const job = said(f, 'job', 'worst_job')
  const step = said(f, 'step')
  return (
    <div className="open-row">
      <dl className="ins-rows">
        <dt>Happened</dt>
        <dd>{f ? happenedOf(f) : i.title}</dd>
        <dt>Why it matters</dt>
        <dd>
          {f ? matterOf(f) : ''}
          {cost ? ` Each time costs about ${cost.text}.` : ''} {impactOf(i).basis}
          {cost?.method ? <span className="muted"> Estimated as: {cost.method}.</span> : null}
        </dd>
        {f?.action.text || fix ? (
          <>
            <dt>Fix</dt>
            <dd>
              {f?.action.text ? <p className="ins-fix">{readable(f.action.text)}</p> : null}
              {fix ? <FixBlock fix={fix} /> : null}
            </dd>
          </>
        ) : null}
      </dl>
      <div className="open-side">
        <dl className="open-facts ins-facts">
          {job ? <Fact name="Job">{job}</Fact> : null}
          {step ? <Fact name="Step">{step}</Fact> : null}
          {f
            ? detailsOf(f).map((d) => (
                <Fact key={d.key} name={factName(i.detector, d.key, d.label)}>
                  <span className="mono">{d.value}</span>
                </Fact>
              ))
            : null}
          <Fact name="Seen">{seenOf(i, now)}</Fact>
          <Fact name="Confidence">
            <Confidence
              confidence={i.confidence}
              {...(f?.rule ? { rule: f.rule } : {})}
              {...(f?.vs ? { vs: f.vs } : {})}
            />
          </Fact>
          <Fact name="Detector">
            {detectorNames[i.detector] ?? 'Unnamed'} <span className="mono muted">{i.detector}</span>
          </Fact>
        </dl>
        <CopyButton
          text={() => insightMarkdown(i, { base: pageBase() })}
          subject="this insight for AI"
          label="Copy for AI"
          variant="secondary"
        />
        <RouteLink
          className="open-leave"
          to={runHref(
            { repo: i.worst.repo, id: i.worst.run_id, attempt: i.worst.attempt },
            f?.job_id ? { job: f.job_id, ...(f.step ? { step: f.step } : {}) } : {},
          )}
        >
          Open the worst run
        </RouteLink>
      </div>
    </div>
  )
}

/** `fleet` is for a list of several repositories: the row names its repository, says when the finding is new, and holds its details only once they were opened. */
export type InsightItemProps = { i: Insight; defaultOpen?: boolean; fleet?: boolean }

/** One finding group as a one-line row (severity, title, yield) that opens in place to what happened, why it matters, a fix to copy and the numbers behind it. */
export const InsightItem = ({ i, defaultOpen = false, fleet = false }: InsightItemProps) => {
  const [open, setOpen] = useState(defaultOpen)
  const [opened, setOpened] = useState(defaultOpen || !fleet)
  const toggle = (): void => {
    setOpened(true)
    setOpen((o) => !o)
  }
  const bodyId = useId()
  const impact = impactOf(i)
  const title = titleOf(i)
  return (
    <li className="ins">
      <h3 className="ins-title">
        <Tooltip title={title} description={detectorNames[i.detector]} disabled={open}>
          {(bind) => (
            <button
              type="button"
              {...bind}
              className="ins-toggle"
              aria-expanded={open}
              aria-controls={bodyId}
              onClick={toggle}
            >
              <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
              <SeverityBadge severity={i.severity} />
              {fleet ? (
                <span className="ins-repo clip">
                  <RepoName repo={i.repo} />
                </span>
              ) : null}
              <span className="ins-name clip">{title}</span>
              {fleet && i.isNew ? <Badge tone="accent">new</Badge> : null}
            </button>
          )}
        </Tooltip>
        <span className="ins-impact" onClick={toggle}>
          <b className="mono">{impact.value}</b> <span className="muted">{impact.unit}</span>
        </span>
      </h3>
      <Collapse open={open} id={bodyId}>
        {opened ? <Body i={i} /> : null}
      </Collapse>
    </li>
  )
}
