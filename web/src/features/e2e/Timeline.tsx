import type { RunKey } from '../../api/api'
import { plural } from '../../lib/format'
import { Empty, ErrorState, Icon, Note, RouteLink, Skeleton, Tooltip } from '../../ui'
import { attemptLabel, attemptOutcome, idleMs, ms, slowest, spanKey } from './derive'
import { useE2ETimeline } from './e2eApi'
import type { Lane, Span } from './types'

const TICKS = [0, 0.25, 0.5, 0.75, 1]

const pctOf = (part: number, total: number): string =>
  `${total > 0 ? Math.min(100, (100 * part) / total) : 0}%`

type LaneProps = {
  lane: Lane
  total: number
  ranks: ReadonlyMap<string, number>
  to: (test: string, retry: number) => string
  dimmed: (s: Span) => boolean
}

const Bar = ({
  span: s,
  total,
  rank,
  to,
  dim,
}: {
  span: Span
  total: number
  rank: number | undefined
  to: string | null
  dim: boolean
}) => {
  const outcome = attemptOutcome[s.status]
  const name = `${s.title || s.spec}, ${s.project ? `${s.project}, ` : ''}${s.retry > 0 ? `retry ${s.retry}, ` : ''}${attemptLabel[s.status].toLowerCase()}, ${ms(s.duration_ms)}${rank ? `, number ${rank} of the slowest` : ''}`
  const shared = {
    className: `tlx-bar is-${outcome}${s.retry > 0 ? ' is-retry' : ''}${rank ? ' is-slow' : ''}${dim ? ' is-dim' : ''}`,
    style: { insetInlineStart: pctOf(s.offset_ms, total), inlineSize: pctOf(s.duration_ms, total) },
    'aria-label': name,
  }
  const mark = rank ? (
    <span className="tlx-rank mono">{rank}</span>
  ) : outcome === 'failed' ? (
    <Icon name="x" size={12} />
  ) : null
  return (
    <Tooltip
      title={s.title || s.spec}
      description={`${s.spec}${s.project ? ` · ${s.project}` : ''} · ${attemptLabel[s.status]}${s.retry > 0 ? ` on retry ${s.retry}` : ''} · ${ms(s.duration_ms)}, from ${ms(s.offset_ms)}`}
    >
      {(bind) =>
        to ? (
          <RouteLink to={to} {...bind} {...shared}>
            {mark}
          </RouteLink>
        ) : (
          <span role="img" tabIndex={0} {...bind} {...shared}>
            {mark}
          </span>
        )
      }
    </Tooltip>
  )
}

const LaneRow = ({ lane, total, ranks, to, dimmed }: LaneProps) => (
  <li className="tlx-lane">
    <span className="tlx-name">
      <span className="clip">{lane.label}</span>
      <span className="tlx-idle mono">
        {Math.round((100 * lane.busy_ms) / Math.max(1, total))}% busy, {ms(idleMs(lane, total))} idle
      </span>
    </span>
    <span className="tlx-track">
      {lane.spans.map((s) => (
        <Bar
          key={spanKey(s)}
          span={s}
          total={total}
          rank={ranks.get(spanKey(s))}
          to={s.test ? to(s.test, s.retry) : null}
          dim={dimmed(s)}
        />
      ))}
    </span>
  </li>
)

/** What each machine or worker did over the run: one lane each, a bar per attempt or spec, and the hatched rest is idle time. */
export const Timeline = ({
  run,
  absent,
  to,
  dimmed,
}: {
  run: RunKey
  absent: string | null
  to: LaneProps['to']
  dimmed: LaneProps['dimmed']
}) => {
  const { currentData: data, isError, reading, error, refetch } = useE2ETimeline(run, absent !== null)
  if (absent !== null || data?.unavailable)
    return (
      <Empty title="The timeline is not available">
        {absent ?? 'No report of this run carries start times.'}
      </Empty>
    )
  if (isError && !data && !reading) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (!data) return <Skeleton lines={6} />
  if (data.lanes.length === 0) return <Empty title="No worker reported a time" />
  const total = data.duration_ms
  const ranks = slowest(data.lanes)
  return (
    <div className="tlx">
      <p className="tlx-key">
        <span className="tlx-key-item">
          <i className="tlx-swatch is-passed" aria-hidden /> Passed
        </span>
        <span className="tlx-key-item">
          <i className="tlx-swatch is-failed" aria-hidden>
            <Icon name="x" size={12} />
          </i>
          Failed
        </span>
        <span className="tlx-key-item">
          <i className="tlx-swatch is-passed is-slow mono" aria-hidden>
            1
          </i>
          The three slowest
        </span>
        <span className="tlx-key-item">
          <i className="tlx-swatch is-idle" aria-hidden /> Idle
        </span>
      </p>
      {data.missing_shards.length > 0 ? (
        <Note icon="alert" tone="warn">
          Shard {data.missing_shards.join(', ')} left no report, so its workers are not drawn.
        </Note>
      ) : null}
      <div className="tlx-axis mono" aria-hidden>
        <span />
        <span className="tlx-ticks">
          {TICKS.map((t) => (
            <span key={t} style={{ insetInlineStart: `${t * 100}%` }}>
              {ms(total * t)}
            </span>
          ))}
        </span>
      </div>
      <ul className="tlx-lanes" aria-label="Lanes by worker">
        {data.lanes.map((l) => (
          <LaneRow key={l.id} lane={l} total={total} ranks={ranks} to={to} dimmed={dimmed} />
        ))}
      </ul>
      {data.truncated > 0 ? (
        <Note icon="info">
          {plural(data.truncated, 'bar')} more were left out to keep the drawing readable.
        </Note>
      ) : null}
    </div>
  )
}
