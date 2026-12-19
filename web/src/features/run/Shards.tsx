import { duration, ratio } from '../../lib/format'
import type { RunView, ShardSet } from '../../model/types'
import { Badge, Cell, Note, Row } from '../../ui'
import { approx, SHARD_TARGET } from './insight'

const saving = (s: ShardSet): number => Math.max(0, s.max_s - s.ideal_s)

export const worstFirst = (sets: ShardSet[]): ShardSet[] =>
  sets.toSorted(
    (a, b) => Number(a.balanced) - Number(b.balanced) || saving(b) - saving(a) || b.ratio - a.ratio,
  )

const SetPanel = ({ s, index }: { s: ShardSet; index: number }) => {
  const max = Math.max(1, ...s.duration_s)
  return (
    <Cell
      id={`shard-${index}`}
      title={s.group}
      span="full"
      meta={`${s.duration_s.length} shards`}
      info="The shards of one matrix should finish at about the same time, because the slowest one sets when the group ends. The dashed line is the even split: the time each shard would take if the work were shared equally."
      menu={{ data: s }}
    >
      <div className="shard-set">
        <p className="shard-verdict">
          <Badge tone="danger">unbalanced</Badge>
          <span>
            The slowest shard takes {ratio(s.ratio)} the average. Target: {ratio(SHARD_TARGET)} or less.
          </span>
          <b className="shard-save">saves ~{approx(saving(s))} per run if balanced</b>
        </p>
        <div className="shard-scroll">
          <div className="shard-bars" style={{ ['--ideal-frac' as string]: String(s.ideal_s / max) }}>
            {s.duration_s.map((d, i) => (
              <div key={s.job_ids[i] ?? i} className="shard-row">
                <span className="mono muted">shard {i}</span>
                <span className="shard-track">
                  <span
                    className={`shard-fill${d > s.ideal_s * SHARD_TARGET ? ' is-hot' : ''}`}
                    style={{ inlineSize: `${(100 * d) / max}%` }}
                  />
                </span>
                <span className="mono">{duration(d)}</span>
              </div>
            ))}
          </div>
        </div>
        <p className="shard-ideal muted">
          Even split: <span className="mono">{duration(s.ideal_s)}</span> per shard
        </p>
      </div>
    </Cell>
  )
}

export const Shards = ({ view }: { view: RunView }) => {
  const sets = worstFirst(view.shards ?? [])
  const bad = sets.filter((s) => !s.balanced)
  const good = sets.filter((s) => s.balanced)
  return (
    <>
      {bad.length ? (
        <Row title="Unbalanced" count={bad.length} hint="worst first">
          <div className="masonry">
            {bad.map((s, i) => (
              <SetPanel key={s.group} s={s} index={i} />
            ))}
          </div>
        </Row>
      ) : null}
      {good.length ? (
        <Note icon="check">
          {good.map((s) => s.group).join(', ')} {good.length === 1 ? 'is' : 'are'} balanced: the slowest shard
          is within {ratio(SHARD_TARGET)} of the average.
        </Note>
      ) : null}
    </>
  )
}
