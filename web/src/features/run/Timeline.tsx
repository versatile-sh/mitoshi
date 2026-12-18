import type { CSSProperties, ReactNode } from 'react'
import { duration } from '../../lib/format'
import type { RunView } from '../../model/types'
import { Cell, StatusIcon } from '../../ui'
import { buildChart, tickLabel, type Chart, type JobRow } from './chart'
import { jobDuration, lanes } from './derive'

const frac = (chart: Chart, s: number): number => Math.max(0, Math.min(1, s / chart.span))

const at = (v: number): CSSProperties => ({ ['--s' as string]: v })

const place = (chart: Chart, from: number, to: number): CSSProperties => ({
  ['--s' as string]: frac(chart, from),
  ['--w' as string]: Math.max(0, frac(chart, to) - frac(chart, from)),
  ['--e' as string]: frac(chart, to),
})

const KINDS = ['setup', 'checkout', 'cache', 'install', 'build', 'test', 'lint', 'upload', 'other']

const Track = ({
  row,
  chart,
  withQueue,
  drift,
}: {
  row: JobRow
  chart: Chart
  withQueue: boolean
  drift: number
}) => {
  const job = row.job
  if (row.kind === 'skipped') return <span className="bar-note">skipped</span>
  if (row.kind === 'cancelled') return <span className="bar-note">cancelled before it started</span>
  if (row.kind === 'idle') return <span className="bar-note">did not start</span>
  const queue =
    withQueue && row.queueTo > row.queueFrom ? (
      <span className="bar-queue" style={place(chart, row.queueFrom, row.queueTo)} />
    ) : null
  if (row.kind === 'waiting')
    return (
      <>
        {queue}
        {withQueue ? null : <span className="bar-note">waiting for a runner</span>}
      </>
    )
  const dur = jobDuration(job, drift)
  const running = job.status === 'in_progress'
  const steps = (job.step_views ?? []).filter((s) => s.duration_s > 0)
  const total = steps.reduce((n, s) => n + s.duration_s, 0) || 1
  const end = row.etaTo > row.runTo ? row.etaTo : row.runTo
  const cls = `bar${running ? ' is-running' : ''}${job.conclusion === 'failure' || job.conclusion === 'timed_out' ? ' is-failed' : ''}${job.conclusion === 'cancelled' ? ' is-cancelled' : ''}`
  return (
    <>
      {queue}
      <span
        className={cls}
        style={place(chart, row.runFrom, row.runTo)}
        title={`${job.name}: ran ${duration(dur)}${row.queue_s > 0 ? `, waited ${duration(row.queue_s)}` : ''}`}
      >
        {steps.map((s) => (
          <span key={s.number} className={`seg kind-${s.kind}`} style={{ flexGrow: s.duration_s / total }} />
        ))}
      </span>
      {row.etaTo > row.runTo ? <span className="bar-eta" style={place(chart, row.runTo, row.etaTo)} /> : null}
      <span className="bar-label mono" style={place(chart, row.runFrom, end)}>
        {duration(dur)}
      </span>
    </>
  )
}

export type TimelineProps = {
  view: RunView
  drift: number
  selected: number | null
  onSelect: (id: number) => void
  withQueue: boolean
  actions?: ReactNode
}

export const Timeline = ({ view, drift, selected, onSelect, withQueue, actions }: TimelineProps) => {
  const chart = buildChart(view, drift, withQueue)
  const ls = lanes(view)
  const count = (view.jobs ?? []).length
  const grid = (
    <div className="tl-grid" aria-hidden>
      {chart.ticks.map((t) => (
        <span key={t} className="tl-line" style={at(frac(chart, t))} />
      ))}
      {chart.now !== null ? <span className="tl-now" style={at(frac(chart, chart.now))} /> : null}
    </div>
  )
  return (
    <Cell
      id="timeline"
      title="Timeline"
      span="full"
      scroll
      actions={actions}
      meta={`${count} ${count === 1 ? 'job' : 'jobs'} · ${duration(chart.span)} ${withQueue ? 'from the first queued job' : 'from the first start'}`}
      info="When each job ran, on one time axis. The bar is the job, coloured by what its steps did. Queue time is the number to the left of the bar, or drawn as hatching when Include queue is on. Click a job to open its steps."
      menu={{
        data: [...chart.rows.values()].map((r) => ({
          job: r.job.name,
          kind: r.kind,
          queue_s: r.queue_s,
          start_s: r.runFrom,
          end_s: r.runTo,
        })),
      }}
    >
      <div className={`timeline${withQueue ? '' : ' has-queue'}`}>
        <div className="tl-axis" aria-hidden>
          <span />
          {withQueue ? null : <span className="tl-queue-head">Queue</span>}
          <div className="tl-ticks">
            {chart.ticks.map((t) => (
              <span key={t} style={at(frac(chart, t))}>
                {tickLabel(t)}
              </span>
            ))}
          </div>
        </div>
        <div className="tl-body">
          {grid}
          {ls.map((lane) => (
            <div key={lane.key} className="tl-lane" role="group" aria-label={lane.label}>
              {lane.jobs.length > 1 ? (
                <p className="tl-group">
                  <span className="tl-group-name">{lane.label}</span>
                  {lane.ratio !== undefined ? (
                    <span className={lane.balanced ? 'ratio is-ok' : 'ratio is-bad'}>
                      {lane.ratio.toFixed(2)}×
                    </span>
                  ) : null}
                </p>
              ) : null}
              {lane.jobs.map((j) => {
                const row = chart.rows.get(j.id)
                if (!row) return null
                return (
                  <button
                    key={j.id}
                    type="button"
                    className={`tl-row${j.id === selected ? ' is-selected' : ''}${row.kind === 'ran' ? '' : ' is-idle'}`}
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
                    {withQueue ? null : (
                      <span
                        className="tl-queue mono"
                        title={row.queue_s > 0 ? `Waited ${duration(row.queue_s)} for a runner` : undefined}
                      >
                        {row.queue_s > 0 && row.kind !== 'skipped' ? duration(row.queue_s) : '–'}
                      </span>
                    )}
                    <span className="bar-track">
                      <Track row={row} chart={chart} withQueue={withQueue} drift={drift} />
                    </span>
                  </button>
                )
              })}
            </div>
          ))}
        </div>
        <ul className="legend" aria-label="Bar colours">
          {KINDS.map((k) => (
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
      </div>
    </Cell>
  )
}
