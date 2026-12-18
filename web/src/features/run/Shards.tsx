import { duration } from '../../lib/format'
import type { RunView } from '../../model/types'
import { Badge, Cell, Empty, Tip } from '../../ui'

export const Shards = ({ view }: { view: RunView }) => {
  const sets = view.shards ?? []
  return (
    <Cell id="shards" span="wide" title="Shard balance" meta="balanced when the slowest is ≤ 1.25× the mean">
      {sets.length === 0 ? (
        <Empty title="No shard sets in this run">
          Jobs of one matrix that should finish together appear here.
        </Empty>
      ) : (
        <div className="shard-sets">
          {sets.map((s) => {
            const max = Math.max(1, ...s.duration_s)
            return (
              <section key={s.group} className="shard-set" aria-label={s.group}>
                <header className="shard-head">
                  <span className="shard-name">{s.group}</span>
                  <Badge tone={s.balanced ? 'ok' : 'danger'}>{s.balanced ? 'balanced' : 'imbalanced'}</Badge>
                  <Tip tip="Slowest shard divided by the mean of all shards">
                    <span className="mono">{s.ratio.toFixed(2)}×</span>
                  </Tip>
                  <span className="muted mono">ideal {duration(s.ideal_s)}</span>
                  {!s.balanced ? (
                    <span className="shard-save mono">saves {duration(s.max_s - s.ideal_s)}</span>
                  ) : null}
                </header>
                <div className="shard-bars" style={{ ['--ideal-frac' as string]: String(s.ideal_s / max) }}>
                  {s.duration_s.map((d, i) => (
                    <div key={s.job_ids[i] ?? i} className="shard-row">
                      <span className="mono muted">#{i}</span>
                      <span className="shard-track">
                        <span
                          className={`shard-fill${d > s.ideal_s * 1.25 ? ' is-hot' : ''}`}
                          style={{ inlineSize: `${(100 * d) / max}%` }}
                        />
                      </span>
                      <span className="mono">{duration(d)}</span>
                    </div>
                  ))}
                </div>
              </section>
            )
          })}
        </div>
      )}
    </Cell>
  )
}
