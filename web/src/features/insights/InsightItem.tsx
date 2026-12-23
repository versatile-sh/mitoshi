import { memo, useCallback, useId, useState, type ReactNode } from 'react'
import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { Finding } from '../../model/types'
import { Badge, Collapse, CopyButton, Icon, RepoName, RouteLink, SeverityBadge, Tooltip } from '../../ui'
import { ago } from '../fleet/ago'
import { Fact } from '../fleet/Fact'
import { detailsOf } from '../run/insight'
import { insightMarkdown } from './copy'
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
    text={() => insightMarkdown(i)}
    subject="this insight for AI"
    label="Copy for AI"
    variant="secondary"
  />
)

/** The address of the run where an insight costs most, at its job and step. */
const worstOf = ({ worst, occurrence: f }: Insight): string =>
  runHref(
    { repo: worst.repo, id: worst.run_id, attempt: worst.attempt },
    f?.job_id ? { job: f.job_id, ...(f.step ? { step: f.step } : {}) } : {},
  )

/** The way to the run where the insight costs most, at its job and step. */
export const OpenWorst = ({ i }: { i: Insight }) => (
  <RouteLink className="open-leave" to={worstOf(i)}>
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

type HeadProps = Pick<Insight, 'severity' | 'isNew'> & {
  title: string
  about: string | undefined
  repo: string | null
  value: string
  unit: string
  worst: string
  open: boolean
  bodyId: string
  onToggle: () => void
}

const Head = memo(
  ({ title, about, repo, severity, isNew, value, unit, worst, open, bodyId, onToggle }: HeadProps) => (
    <h3 className="ins-title" data-context={worst}>
      <Tooltip title={title} description={about} disabled={open}>
        {(bind) => (
          <button
            type="button"
            {...bind}
            className="ins-toggle"
            aria-expanded={open}
            aria-controls={bodyId}
            onClick={onToggle}
          >
            <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
            <SeverityBadge severity={severity} />
            {repo === null ? null : (
              <span className="ins-repo clip">
                <RepoName repo={repo} />
              </span>
            )}
            <span className="ins-name clip">{title}</span>
            {isNew ? <Badge tone="accent">new</Badge> : null}
          </button>
        )}
      </Tooltip>
      <span className="ins-impact" onClick={onToggle}>
        <b className="mono">{value}</b> <span className="muted">{unit}</span>
      </span>
    </h3>
  ),
)
Head.displayName = 'InsightHead'

/** `one` is for a list of one repository, whose rows do not name it. */
export type InsightItemProps = { i: Insight; one?: boolean; defaultOpen?: boolean }

/** One finding group as a one-line row (severity, repository, title, yield) that opens in place to what happened, why it matters, a fix to copy and the numbers behind it. */
export const InsightItem = memo(({ i, one = false, defaultOpen = false }: InsightItemProps) => {
  const [open, setOpen] = useState(defaultOpen)
  const [opened, setOpened] = useState(defaultOpen)
  const toggle = useCallback((): void => {
    setOpened(true)
    setOpen((o) => !o)
  }, [])
  const bodyId = useId()
  return (
    <li className="ins">
      <Head
        title={titleOf(i)}
        about={detectorNames[i.detector]}
        repo={one ? null : i.repo}
        severity={i.severity}
        isNew={i.isNew}
        {...impactOf(i)}
        worst={worstOf(i)}
        open={open}
        bodyId={bodyId}
        onToggle={toggle}
      />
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
})
InsightItem.displayName = 'InsightItem'
