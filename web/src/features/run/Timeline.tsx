import { duration } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { Cell, StatusIcon, Tip } from '../../ui'
import { jobDuration, lanes, runSpan } from './derive'

const ticks = (span: number): number[] => {
  const steps = [30, 60, 120, 300, 600, 900, 1800, 3600]
  const step = steps.find((s) => span / s <= 8) ?? 3600
  return Array.from({ length: Math.floor(span / step) + 1 }, (_, i) => i * step)
}

const Bar = ({ job, span, d }: { job: JobView; span: number; d: number }) => {
  const dur = jobDuration(job, d)
  const start = job.offset_s + job.queue_s
  const running = job.status === 'in_progress'
  const eta = running && job.progress ? job.progress.eta_s : 0
  const pct = (v: number) => `${(100 * v) / span}%`
  const steps = job.step_views ?? []
  const total = steps.reduce((n, s) => n + s.duration_s, 0) || 1
  return (
    <div className="bar-track">
      {job.queue_s > 0 ? (
        <span
          className="bar-queue"
          style={{ insetInlineStart: pct(job.offset_s), inlineSize: pct(job.queue_s) }}
        />
      ) : null}
      {job.status !== 'queued' ? (
        <span
          className={`bar-run${running ? ' is-running' : ''}${job.conclusion === 'failure' ? ' is-failed' : ''}`}
          style={{ insetInlineStart: pct(start), inlineSize: pct(Math.max(dur, span / 400)) }}
        >
          {steps.map((s) =>
            s.duration_s > 0 ? (
              <span
                key={s.number}
                className={`seg kind-${s.kind}`}
                style={{ flexGrow: s.duration_s / total }}
              />
            ) : null,
          )}
        </span>
      ) : null}
      {eta > 0 ? (
        <span className="bar-eta" style={{ insetInlineStart: pct(start + dur), inlineSize: pct(eta) }} />
      ) : null}
    </div>
  )
}

export const Timeline = ({
  view,
  drift,
  selected,
  onSelect,
}: {
  view: RunView
  drift: number
  selected: number | null
  onSelect: (id: number) => void
}) => {
  const span = runSpan(view, drift)
  const now = view.elapsed_s + drift
  const ls = lanes(view)
  const running = view.run.status !== 'completed'
  return (
    <Cell
      id="timeline"
      span="wide"
      title="Timeline"
      meta={`${(view.jobs ?? []).length} jobs · ${duration(span)} span`}
    >
      <div className="timeline" style={{ ['--now-frac' as string]: String(Math.min(1, now / span)) }}>
        <div className="tl-axis" aria-hidden>
          <span />
          <div className="tl-ticks">
            {ticks(span).map((t) => (
              <span key={t} style={{ insetInlineStart: `${(100 * t) / span}%` }}>
                {duration(t)}
              </span>
            ))}
          </div>
        </div>
        {ls.map((lane) => (
          <div key={lane.key} className="tl-lane" role="group" aria-label={lane.label}>
            {lane.jobs.length > 1 ? (
              <div className="tl-group">
                <span className="tl-group-name">{lane.label}</span>
                {lane.ratio !== undefined ? (
                  <Tip tip={`Slowest shard against the mean of its siblings. Balanced at 1.25× or less.`}>
                    <span className={lane.balanced ? 'ratio is-ok' : 'ratio is-bad'}>
                      {lane.ratio.toFixed(2)}×
                    </span>
                  </Tip>
                ) : null}
              </div>
            ) : null}
            {lane.jobs.map((j) => (
              <button
                key={j.id}
                type="button"
                className={`tl-row${j.id === selected ? ' is-selected' : ''}`}
                onClick={() => onSelect(j.id)}
                aria-pressed={j.id === selected}
              >
                <span className="tl-name">
                  <StatusIcon status={j.status} conclusion={j.conclusion} size={14} />
                  <span className="tl-label">
                    {lane.jobs.length > 1 ? `shard ${j.index ?? ''}`.trim() : j.name}
                  </span>
                  {j.critical ? <span className="crit" title="On the critical path" /> : null}
                </span>
                <Bar job={j} span={span} d={drift} />
                <span className="tl-dur mono">{duration(jobDuration(j, drift))}</span>
              </button>
            ))}
          </div>
        ))}
        {running ? <span className="tl-now" aria-hidden /> : null}
      </div>
      <ul className="legend" aria-label="Step kinds">
        {['setup', 'checkout', 'cache', 'install', 'build', 'test', 'lint', 'upload', 'other'].map((k) => (
          <li key={k}>
            <i className={`swatch kind-${k}`} />
            {k}
          </li>
        ))}
        <li>
          <i className="swatch swatch-queue" />
          queued
        </li>
        <li>
          <i className="swatch swatch-eta" />
          estimated remaining
        </li>
      </ul>
    </Cell>
  )
}
