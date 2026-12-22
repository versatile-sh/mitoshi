import { useState } from 'react'
import { runHref } from '../../app/route'
import { plural, usd } from '../../lib/format'
import type { Finding, RunRef, RunView, Severity } from '../../model/types'
import {
  Badge,
  Button,
  CopyButton,
  capped,
  Note,
  RouteLink,
  Row,
  SeverityBadge,
  ShareStack,
  Tip,
  Tooltip,
  type ShareDatum,
  type Tone,
} from '../../ui'
import { costOf, fixOf, happenedOf, matterOf } from '../insights/explain'
import { findingMarkdown, findingsMarkdown, pageBase } from '../insights/copy'
import { ConfidenceBadge, FixBlock } from '../insights/parts'
import { DataSources } from './DataSources'
import {
  approx,
  byImpact,
  compareOf,
  detailsOf,
  plainTitle,
  savingOf,
  savingShort,
  type Compare,
} from './insight'

const severityTone = (s: Severity): 'danger' | 'warn' | 'neutral' =>
  s === 'critical' || s === 'high' ? 'danger' : s === 'medium' ? 'warn' : 'neutral'

const Comparison = ({ c, severity }: { c: Compare; severity: Severity }) => {
  const width = (v: number) => `${Math.max(2, Math.min(100, c.scale > 0 ? (100 * v) / c.scale : 0))}%`
  return (
    <div className="cmp">
      <div className="cmp-row">
        <span className="cmp-label">
          <b>Now</b> {c.now.label}
        </span>
        <span className="cmp-track" aria-hidden>
          <span
            className={`cmp-fill tone-${severityTone(severity)}`}
            style={{ inlineSize: width(c.now.v) }}
          />
        </span>
        <span className="cmp-value mono">{c.now.text}</span>
      </div>
      <div className="cmp-row">
        <span className="cmp-label">
          <b>Ideal</b> {c.ideal.label}
        </span>
        <span className="cmp-track" aria-hidden>
          <span className="cmp-fill tone-ok" style={{ inlineSize: width(c.ideal.v) }} />
        </span>
        <span className="cmp-value mono">{c.ideal.text}</span>
      </div>
      {c.verdict ? <p className="cmp-verdict">{c.verdict}</p> : null}
    </div>
  )
}

export const InsightCard = ({
  f,
  onOpenJob,
  run,
}: {
  f: Finding
  onOpenJob: (id: number) => void
  run?: RunRef | undefined
}) => {
  const compare = compareOf(f)
  const saving = savingOf(f)
  const details = detailsOf(f)
  const title = plainTitle(f)
  const fix = fixOf(f, { repo: run?.repo })
  const cost = costOf(f)
  const matter = matterOf(f)
  const stepHref = run && f.job_id && f.step ? runHref(run, { job: f.job_id, step: f.step }) : null
  return (
    <li className="insight">
      <div className="insight-head">
        <SeverityBadge severity={f.severity} />
        {f.provisional ? (
          <Tip tip="The run is still going, so this may change when it ends.">
            <Badge tone="neutral">not final</Badge>
          </Tip>
        ) : null}
        <ConfidenceBadge
          confidence={f.confidence}
          {...(f.rule ? { rule: f.rule } : {})}
          {...(f.vs ? { vs: f.vs } : {})}
        />
        {run ? (
          <CopyButton
            text={() => findingMarkdown(f, run, { base: pageBase() })}
            subject={`${f.detector} insight for AI`}
            label="Copy for AI"
            className="insight-copy"
          />
        ) : null}
        {saving ? <span className="insight-save">{saving}</span> : null}
      </div>
      {f.job_id ? (
        <button
          type="button"
          className="insight-title as-link"
          onClick={() => f.job_id && onOpenJob(f.job_id)}
        >
          {title}
        </button>
      ) : (
        <h3 className="insight-title">{title}</h3>
      )}
      <p className="insight-happened">{happenedOf(f)}</p>
      {compare ? <Comparison c={compare} severity={f.severity} /> : null}
      {matter || cost ? (
        <p className="insight-why">
          <b>Why it matters</b> {matter}
          {cost ? ` This run lost about ${cost.text}.` : ''}
          {cost?.method ? <span className="muted"> Estimated as: {cost.method}.</span> : null}
        </p>
      ) : null}
      {f.action.text ? (
        <div className="insight-todo">
          <p>
            <b>What to do</b> {f.action.text}
          </p>
          {fix ? <FixBlock fix={fix} /> : null}
        </div>
      ) : null}
      {stepHref ? (
        <p className="insight-where">
          <RouteLink to={stepHref}>Open the step log</RouteLink>
        </p>
      ) : null}
      <details className="insight-details">
        <summary>Details</summary>
        <dl>
          {details.map((d) => (
            <div key={d.key}>
              <dt>{d.label}</dt>
              <dd className="mono">{d.value}</dd>
            </div>
          ))}
          {f.vs ? (
            <div>
              <dt>Compared with</dt>
              <dd>{f.vs}</dd>
            </div>
          ) : null}
          <div>
            <dt>Applies to</dt>
            <dd>{f.target}</dd>
          </div>
          <div>
            <dt>Check</dt>
            <dd className="mono">{f.detector}</dd>
          </div>
          {f.rule ? (
            <div>
              <dt>Rule</dt>
              <dd>{f.rule}</dd>
            </div>
          ) : null}
          <div>
            <dt>Confidence</dt>
            <dd>{f.confidence}</dd>
          </div>
        </dl>
      </details>
    </li>
  )
}

export const rankInsights = (view: RunView): Finding[] => (view.analysis.findings ?? []).toSorted(byImpact)

export const InsightList = ({
  list,
  onOpenJob,
  run,
}: {
  list: Finding[]
  onOpenJob: (id: number) => void
  run?: RunRef | undefined
}) => (
  <ul className="insight-list">
    {list.map((f) => (
      <InsightCard key={f.id} f={f} onOpenJob={onOpenJob} run={run} />
    ))}
  </ul>
)

/** One line per finding for a dashboard panel: severity, the title cut to one line, the saving; the full text opens in the tooltip and the row opens the Insights tab. */
export const InsightBrief = ({ list, to }: { list: Finding[]; to: string }) => (
  <div className="brief">
    <div className="brief-head" aria-hidden>
      <span>Severity</span>
      <span>Finding</span>
      <span>Saving</span>
    </div>
    <ul className="brief-list">
      {list.map((f) => {
        const title = plainTitle(f)
        const saving = savingShort(f)
        return (
          <li key={f.id} className="brief-row">
            <SeverityBadge severity={f.severity} />
            <Tooltip title={title} description={happenedOf(f)}>
              {(bind) => (
                <RouteLink to={to} {...bind} className="brief-title row-link clip">
                  {title}
                </RouteLink>
              )}
            </Tooltip>
            {saving ? <span className="brief-save mono">{saving}</span> : null}
          </li>
        )
      })}
    </ul>
  </div>
)

const GROUPS: { title: string; hint: string; of: Severity[] }[] = [
  { title: 'Fix first', hint: 'high impact on time or reliability', of: ['critical', 'high'] },
  { title: 'Worth a look', hint: 'medium impact', of: ['medium'] },
  { title: 'Good to know', hint: 'low impact or information', of: ['low', 'info'] },
]

export const GROUP_CAP = 3

const InsightGroup = ({
  title,
  hint,
  part,
  onOpenJob,
  run,
}: {
  title: string
  hint: string
  part: Finding[]
  onOpenJob: (id: number) => void
  run: RunRef
}) => {
  const [open, setOpen] = useState(false)
  const { rows, hidden } = capped(part, GROUP_CAP)
  const shown = open ? part : rows
  return (
    <Row title={title} count={part.length} hint={hint}>
      <InsightList list={shown} onOpenJob={onOpenJob} run={run} />
      {hidden > 0 ? (
        <div className="insight-more">
          <Button aria-expanded={open} onClick={() => setOpen((o) => !o)}>
            {open ? 'Show fewer' : `Show ${hidden} more`}
          </Button>
        </div>
      ) : null}
    </Row>
  )
}

const SEVERITY_SHARE: { severity: Severity; label: string; tone: Tone }[] = [
  { severity: 'critical', label: 'Critical', tone: 'danger' },
  { severity: 'high', label: 'High', tone: 'warn' },
  { severity: 'medium', label: 'Medium', tone: 'accent' },
  { severity: 'low', label: 'Low', tone: 'info' },
  { severity: 'info', label: 'Info', tone: 'neutral' },
]

/** Findings counted per severity, most severe first, as the segments of a share chart. */
export const severityShares = (findings: readonly Finding[]): ShareDatum[] =>
  SEVERITY_SHARE.map(({ severity, label, tone }) => ({
    key: severity,
    label,
    tone,
    value: findings.filter((f) => f.severity === severity).length,
  }))

export const Insights = ({ view, onOpenJob }: { view: RunView; onOpenJob: (id: number) => void }) => {
  const list = (view.analysis.findings ?? []).toSorted(byImpact)
  const t = view.analysis.totals
  if (list.length === 0)
    return (
      <>
        <Note icon="check">Nothing to fix in this run. Every check that had its data passed.</Note>
        <DataSources view={view} />
      </>
    )
  return (
    <>
      <div className="insights-head">
        <p className="insights-sum">
          {plural(list.length, 'insight')}
          {t.saved_s ? (
            <>
              . Fixing them could save <b>~{approx(t.saved_s)}</b> per run
              {t.saved_usd ? ` (${usd(t.saved_usd)})` : ''}.
            </>
          ) : null}
        </p>
        <DataSources view={view} />
        <CopyButton
          text={() => findingsMarkdown(list, view.run, { base: pageBase(), runs: 1 }, t.saved_s ?? 0)}
          subject="all insights for AI"
          label="Copy all for AI"
          className="insights-copy"
        />
      </div>
      <ShareStack data={severityShares(list)} label="Insights by severity" />
      {GROUPS.map((g) => {
        const part = list.filter((f) => g.of.includes(f.severity))
        return part.length ? (
          <InsightGroup
            key={g.title}
            title={g.title}
            hint={g.hint}
            part={part}
            onOpenJob={onOpenJob}
            run={view.run}
          />
        ) : null
      })}
    </>
  )
}
