import type { Finding, RunView, Severity } from '../../model/types'
import { Badge, Note, Row, SeverityBadge, Tip } from '../../ui'
import { approx, byImpact, compareOf, detailsOf, plainTitle, savingOf, type Compare } from './insight'
import { usd } from '../../lib/format'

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

export const InsightCard = ({ f, onOpenJob }: { f: Finding; onOpenJob: (id: number) => void }) => {
  const compare = compareOf(f)
  const saving = savingOf(f)
  const details = detailsOf(f)
  const title = plainTitle(f)
  return (
    <li className="insight">
      <div className="insight-head">
        <SeverityBadge severity={f.severity} />
        {f.provisional ? (
          <Tip tip="The run is still going, so this may change when it ends.">
            <Badge tone="neutral">not final</Badge>
          </Tip>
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
      {compare ? <Comparison c={compare} severity={f.severity} /> : null}
      {f.action.text ? (
        <p className="insight-todo">
          <b>What to do</b> {f.action.text}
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
          <div>
            <dt>Confidence</dt>
            <dd>{f.confidence}</dd>
          </div>
        </dl>
      </details>
    </li>
  )
}

export const topInsights = (view: RunView, n: number): Finding[] =>
  (view.analysis.findings ?? []).toSorted(byImpact).slice(0, n)

export const InsightList = ({ list, onOpenJob }: { list: Finding[]; onOpenJob: (id: number) => void }) => (
  <ul className="insight-list">
    {list.map((f) => (
      <InsightCard key={f.id} f={f} onOpenJob={onOpenJob} />
    ))}
  </ul>
)

const GROUPS: { title: string; hint: string; of: Severity[] }[] = [
  { title: 'Fix first', hint: 'high impact on time or reliability', of: ['critical', 'high'] },
  { title: 'Worth a look', hint: 'medium impact', of: ['medium'] },
  { title: 'Good to know', hint: 'low impact or information', of: ['low', 'info'] },
]

export const Insights = ({ view, onOpenJob }: { view: RunView; onOpenJob: (id: number) => void }) => {
  const list = (view.analysis.findings ?? []).toSorted(byImpact)
  const t = view.analysis.totals
  if (list.length === 0)
    return (
      <Note icon="check">
        Nothing to fix in this run. Every check that had its data passed; the Data marker in the header shows
        what was missing.
      </Note>
    )
  return (
    <>
      <p className="insights-sum">
        {list.length} {list.length === 1 ? 'insight' : 'insights'}
        {t.saved_s ? (
          <>
            . Fixing them could save <b>~{approx(t.saved_s)}</b> per run
            {t.saved_usd ? ` (${usd(t.saved_usd)})` : ''}.
          </>
        ) : null}
      </p>
      {GROUPS.map((g) => {
        const part = list.filter((f) => g.of.includes(f.severity))
        return part.length ? (
          <Row key={g.title} title={g.title} count={part.length} hint={g.hint}>
            <InsightList list={part} onOpenJob={onOpenJob} />
          </Row>
        ) : null
      })}
    </>
  )
}
