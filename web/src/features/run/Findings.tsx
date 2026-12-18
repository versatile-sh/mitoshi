import { duration, metric, usd } from '../../lib/format'
import type { Finding, RunView } from '../../model/types'
import { Badge, Cell, Empty, SeverityBadge, Tip } from '../../ui'

const rank = { critical: 0, high: 1, medium: 2, low: 3, info: 4 }

const Item = ({ f, onSelect }: { f: Finding; onSelect: (id: number) => void }) => {
  const ev = Object.entries(f.evidence ?? {}).slice(0, 3)
  const save = f.savings.seconds ? duration(f.savings.seconds) : f.savings.usd ? usd(f.savings.usd) : null
  return (
    <li className="finding">
      <div className="finding-head">
        <SeverityBadge severity={f.severity} />
        <span className="finding-id mono">{f.detector}</span>
        {f.provisional ? (
          <Tip tip="The run is still going; this may change when it ends">
            <Badge tone="neutral">provisional</Badge>
          </Tip>
        ) : null}
        {save ? <span className="finding-save mono">saves {save}</span> : null}
      </div>
      {f.job_id ? (
        <button
          type="button"
          className="finding-title as-link"
          onClick={() => f.job_id && onSelect(f.job_id)}
        >
          {f.title}
        </button>
      ) : (
        <p className="finding-title">{f.title}</p>
      )}
      <p className="finding-vs">
        <span className="muted">versus</span> {f.vs}
      </p>
      {ev.length ? (
        <dl className="finding-ev">
          {ev.map(([k, m]) => (
            <div key={k}>
              <dt>{k.replace(/_/g, ' ')}</dt>
              <dd className="mono">{metric(m)}</dd>
            </div>
          ))}
        </dl>
      ) : null}
      {f.action.text ? <p className="finding-action">{f.action.text}</p> : null}
    </li>
  )
}

export const Findings = ({ view, onSelect }: { view: RunView; onSelect: (id: number) => void }) => {
  const list = (view.analysis.findings ?? []).toSorted((a, b) => rank[a.severity] - rank[b.severity])
  return (
    <Cell id="findings" title="Findings" meta={list.length ? `${list.length}` : undefined}>
      {list.length === 0 ? (
        <Empty title="Nothing to fix in this run">
          Every detector that had its inputs passed. Skipped detectors are listed under Coverage.
        </Empty>
      ) : (
        <ol className="findings-list">
          {list.map((f) => (
            <Item key={f.id} f={f} onSelect={onSelect} />
          ))}
        </ol>
      )}
    </Cell>
  )
}
