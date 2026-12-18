import type { RunView } from '../../model/types'
import { Badge, Cell } from '../../ui'

export const Coverage = ({ view }: { view: RunView }) => {
  const c = view.analysis.coverage
  const skipped = c?.skipped ?? []
  return (
    <Cell id="coverage" title="Coverage" meta={view.analysis.engine}>
      <div className="coverage">
        <p className="cov-row">
          <span className="muted">Sources</span>
          {(c?.sources ?? []).map((s) => (
            <Badge key={s} tone="accent">
              {s}
            </Badge>
          ))}
        </p>
        {skipped.length ? (
          <ul className="cov-skipped">
            {skipped.map((s) => (
              <li key={s.id}>
                <span className="mono">{s.id}</span>
                <span className="muted">{s.reason}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="muted">Every detector had its inputs.</p>
        )}
        <p className="cov-note muted">
          Skipped detectors are not a clean bill of health: they had no data to judge.
        </p>
      </div>
    </Cell>
  )
}
