import { useId, useState, type ReactNode } from 'react'
import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { Finding } from '../../model/types'
import { Badge, Collapse, CopyButton, Icon, RepoName, RouteLink, SeverityBadge, Tooltip } from '../../ui'
import { ago } from '../fleet/ago'
import { Fact } from '../fleet/Fact'
import { detailsOf } from '../run/insight'
import { insightMarkdown, pageBase } from './copy'
import { costOf, fixOf, happenedOf, matterOf, readable, titleOf } from './explain'
import { impactOf } from './impact'
import { Confidence, FixBlock } from './parts'
import { detectorNames, type Insight } from './types'

const list = new Intl.ListFormat('en', { style: 'long', type: 'conjunction' })

const seenOf = (i: Insight, now: number): string => {
  const where = list.format(i.workflows)
  if (i.count <= 1) return `Once, ${ago(i.lastSeen, now)}, in ${where}`
  return `${i.count} times in ${plural(i.runs, 'run')} of ${where}. First ${ago(i.firstSeen, now)}, last ${ago(i.lastSeen, now)}`
}

const factName = (detector: string, key: string, label: string): string =>
  key === 'mean_s' && detector !== 'PAR001' ? 'Average' : label

/** The numbers behind a finding by their names; two numbers of one name are one fact. */
export const numbersOf = (f: Finding): [name: string, value: string][] => {
  const all = new Map<string, string[]>()
  for (const { key, label, value } of detailsOf(f)) {
    const name = factName(f.detector, key, label)
    all.set(name, [...(all.get(name) ?? []), value])
  }
  return [...all].map(([name, values]) => [name, values.join(', ')])
}

const said = (f: Finding | null, ...keys: string[]): string =>
  keys.map((k) => f?.untrusted?.[k]).find(Boolean) ?? ''

/** Puts an insight on the clipboard as a prompt. */
export const CopyInsight = ({ i }: { i: Insight }) => (
  <CopyButton
    text={() => insightMarkdown(i, { base: pageBase() })}
    subject="this insight for AI"
    label="Copy for AI"
    variant="secondary"
  />
)

/** The way to the run where the insight costs most, at its job and step. */
export const OpenWorst = ({ i: { worst, occurrence: f } }: { i: Insight }) => (
  <RouteLink
    className="open-leave"
    to={runHref(
      { repo: worst.repo, id: worst.run_id, attempt: worst.attempt },
      f?.job_id ? { job: f.job_id, ...(f.step ? { step: f.step } : {}) } : {},
    )}
  >
    Open the worst run
  </RouteLink>
)

/** What happened, why it matters, a fix to copy and the numbers behind an insight; `children` stand under those. */
export const InsightBody = ({ i, children }: { i: Insight; children?: ReactNode }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const f = i.occurrence
  const cost = f ? costOf(f) : null
  const fix = f ? fixOf(f, { repo: i.repo, workflow: i.workflows[0] }) : null
  const job = said(f, 'job', 'worst_job')
  const step = said(f, 'step')
  return (
    <div className="open-row">
      <dl className="open-said">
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
        <dl className="open-facts is-wide">
          {job ? <Fact name="Job">{job}</Fact> : null}
          {step ? <Fact name="Step">{step}</Fact> : null}
          {f
            ? numbersOf(f).map(([name, value]) => (
                <Fact key={name} name={name}>
                  <span className="mono">{value}</span>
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
        {children}
      </div>
    </div>
  )
}

/** `one` is for a list of one repository, whose rows do not name it. */
export type InsightItemProps = { i: Insight; one?: boolean; defaultOpen?: boolean }

/** One finding group as a one-line row (severity, repository, title, yield) that opens in place to what happened, why it matters, a fix to copy and the numbers behind it. */
export const InsightItem = ({ i, one = false, defaultOpen = false }: InsightItemProps) => {
  const [open, setOpen] = useState(defaultOpen)
  const [opened, setOpened] = useState(defaultOpen)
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
              {one ? null : (
                <span className="ins-repo clip">
                  <RepoName repo={i.repo} />
                </span>
              )}
              <span className="ins-name clip">{title}</span>
              {i.isNew ? <Badge tone="accent">new</Badge> : null}
            </button>
          )}
        </Tooltip>
        <span className="ins-impact" onClick={toggle}>
          <b className="mono">{impact.value}</b> <span className="muted">{impact.unit}</span>
        </span>
      </h3>
      <Collapse open={open} id={bodyId}>
        {opened ? (
          <InsightBody i={i}>
            <CopyInsight i={i} />
            <OpenWorst i={i} />
          </InsightBody>
        ) : null}
      </Collapse>
    </li>
  )
}
