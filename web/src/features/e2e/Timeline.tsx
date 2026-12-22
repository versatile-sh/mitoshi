import type { RunKey } from '../../api/api'
import { plural } from '../../lib/format'
import { Empty, ErrorState, Icon, Note, RouteLink, Tooltip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import {
  attemptLabel,
  attemptOutcome,
  balanceText,
  idleMs,
  laneName,
  lanesOf,
  machinesOf,
  ms,
  slowest,
  spanKey,
  type Axis,
  type Machine,
} from './derive'
import { useE2ETimeline } from './e2eApi'
import { MachineForecast } from './MachineForecast'
import { Waiting } from './parts'
import { ALL_TOOLS, listText, stackName } from './stacks'
import type { E2ERun, Lane, Span } from './types'

const TICKS = [0, 0.25, 0.5, 0.75, 1]

const pctOf = (part: number, total: number): string =>
  `${total > 0 ? Math.min(100, (100 * part) / total) : 0}%`

const at = (from: number, length: number, axis: Axis) => ({
  insetInlineStart: pctOf(from - axis.from, axis.total),
  inlineSize: pctOf(length, axis.total),
})

type LaneProps = {
  machine: Machine
  lane: Lane
  axis: Axis
  ranks: ReadonlyMap<string, number>
  to: (test: string, attempt: number) => string
  dimmed: (s: Span) => boolean
}

const Bar = ({
  span: s,
  axis,
  rank,
  to,
  dim,
}: {
  span: Span
  axis: Axis
  rank: number | undefined
  to: string | null
  dim: boolean
}) => {
  const outcome = attemptOutcome[s.status]
  const name = `${s.title || s.spec}, ${s.project ? `${s.project}, ` : ''}${s.retry > 0 ? `retry ${s.retry}, ` : ''}${attemptLabel[s.status].toLowerCase()}, ${ms(s.duration_ms)}${rank ? `, number ${rank} of the slowest` : ''}`
  const shared = {
    className: `tlx-bar is-${outcome}${s.retry > 0 ? ' is-retry' : ''}${rank ? ' is-slow' : ''}${dim ? ' is-dim' : ''}`,
    style: at(s.offset_ms, s.duration_ms, axis),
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
      description={`${s.spec}${s.project ? ` · ${s.project}` : ''} · ${attemptLabel[s.status]}${s.retry > 0 ? ` on retry ${s.retry}` : ''} · ${ms(s.duration_ms)}, from ${ms(s.offset_ms - axis.from)}`}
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

const LostLane = ({ name, partly }: { name: string; partly: boolean }) => (
  <li className="tlx-lane">
    <span className="tlx-name">
      <span className="clip">{name}</span>
      <span className="tlx-idle">{partly ? 'one of its machines' : 'every worker'}</span>
    </span>
    <span className="tlx-track is-lost">No report, so its work is not known</span>
  </li>
)

const LaneRow = ({ machine, lane, axis, ranks, to, dimmed }: LaneProps) => (
  <li className="tlx-lane">
    <span className="tlx-name">
      <ClipText>{laneName(machine, lane)}</ClipText>
      <span className="tlx-idle mono">
        {Math.min(100, Math.round((100 * lane.busy_ms) / Math.max(1, machine.up.total)))}% busy,{' '}
        {ms(idleMs(lane, machine.up))} idle
      </span>
    </span>
    <span className="tlx-track">
      <span className="tlx-up" style={at(machine.up.from, machine.up.total, axis)} aria-hidden />
      {lane.spans.map((s) => (
        <Bar
          key={spanKey(s)}
          span={s}
          axis={axis}
          rank={ranks.get(spanKey(s))}
          to={s.test ? to(s.test, s.attempt) : null}
          dim={dimmed(s)}
        />
      ))}
    </span>
  </li>
)

/** What each machine or worker did over the run: one lane each, a bar per attempt or file, hatched where the machine was up with nothing to run. */
export const Timeline = ({
  run,
  tools,
  absent,
  to,
  dimmed,
}: {
  run: RunKey
  tools: readonly Pick<E2ERun, 'framework' | 'shards' | 'unavailable'>[]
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
  if (!data) return <Waiting reading={reading} lines={6} />
  const [only, ...others] = tools
  const single = others.length === 0 ? only : undefined
  const { lanes, axis } = lanesOf(data, single?.framework ?? ALL_TOOLS)
  if (lanes.length === 0) return <Empty title="No worker reported a time" />
  const ranks = slowest(lanes)
  const machines = machinesOf(lanes)
  const balance = balanceText(machines, single?.shards ?? null)
  const timeless = tools.filter((t) => t.unavailable.includes('start_times'))
  return (
    <div className="tlx">
      {single ? (
        <MachineForecast answer={data.machines.find((m) => m.framework === single.framework)} />
      ) : null}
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
        {balance ? <span className="tlx-balance mono">{balance}</span> : null}
      </p>
      <div className="tlx-plot">
        <div className="tlx-axis mono" aria-hidden>
          <span />
          <span className="tlx-ticks">
            {TICKS.map((t) => (
              <span key={t} style={{ insetInlineStart: `${t * 100}%` }}>
                {ms(axis.total * t)}
              </span>
            ))}
          </span>
        </div>
        <ul className="tlx-lanes" aria-label="Lanes by worker">
          {machines.flatMap((m) =>
            m.lanes.map((l) => (
              <LaneRow key={l.id} machine={m} lane={l} axis={axis} ranks={ranks} to={to} dimmed={dimmed} />
            )),
          )}
          {tools.flatMap((t) =>
            (t.shards?.missing ?? []).map((n) => (
              <LostLane
                key={`${t.framework} ${n}`}
                name={single ? `Shard ${n}` : `${stackName(t.framework)}, shard ${n}`}
                partly={t.shards?.reported.includes(n) ?? false}
              />
            )),
          )}
        </ul>
      </div>
      {timeless.length > 0 ? (
        <Note icon="info">
          {listText(timeless.map((t) => stackName(t.framework)))}{' '}
          {timeless.length === 1 ? 'reports' : 'report'} no start times, so{' '}
          {timeless.length === 1 ? 'its' : 'their'} work is not drawn.
        </Note>
      ) : null}
      {data.truncated > 0 ? (
        <Note icon="info">{plural(data.truncated, 'more bar')} left out to keep the drawing readable.</Note>
      ) : null}
    </div>
  )
}
