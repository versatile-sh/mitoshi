import { useEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from 'react'
import { runHref, useHash } from '../../app/route'
import { duration, plural, ratio } from '../../lib/format'
import { isFailedConclusion } from '../../model/conclusion'
import { stepLabel } from '../../model/read'
import type { RunView } from '../../model/types'
import { Cell, Empty, Kbd, RouteLink, StatusIcon, statusLook, Switch, Tooltip } from '../../ui'
import { Caret } from './Caret'
import { tickLabel } from '../../lib/chart/tickLabel'
import { buildChart, orderedLanes, readout, type Chart, type JobRow, type Span } from './chart'
import { groupLook, jobDuration, lanes as lanesOf, wallOf } from './derive'
import { flipGroup, groupOpen, groupsOf, writeGroups, type Groups } from './groups'
import {
  entriesOf,
  jobKey,
  readSide,
  tabStopOf,
  type Entry,
  type GroupEntry,
  type JobEntry,
  type ReadSide,
  type StepEntry,
} from './timeline'
import './parts.css'
import './timeline.css'

const KINDS = ['setup', 'checkout', 'cache', 'install', 'build', 'test', 'lint', 'upload', 'other']

const NO_STEPS: ReadonlySet<number> = new Set()

const frac = (chart: Chart, s: number): number => Math.max(0, Math.min(1, s / chart.span))

const at = (v: number): CSSProperties => ({ ['--s' as string]: v })

const place = (chart: Chart, from: number, to: number): CSSProperties => ({
  ['--s' as string]: frac(chart, from),
  ['--w' as string]: Math.max(0, frac(chart, to) - frac(chart, from)),
  ['--e' as string]: frac(chart, to),
})

const Readout = ({ chart, from, to, text }: { chart: Chart; from: number; to: number; text: string }) => {
  const side: ReadSide = readSide(frac(chart, from), frac(chart, to))
  return (
    <span className={`bar-read mono is-${side}`} style={place(chart, from, to)} aria-hidden>
      {text}
    </span>
  )
}

const JobTrack = ({
  row,
  chart,
  withQueue,
  drift,
  text,
}: {
  row: JobRow
  chart: Chart
  withQueue: boolean
  drift: number
  text: string
}) => {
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
  const job = row.job
  const dur = jobDuration(job, drift)
  const running = job.status === 'in_progress'
  const steps = (job.step_views ?? []).filter((s) => s.duration_s > 0)
  const total = steps.reduce((n, s) => n + s.duration_s, 0) || 1
  const end = Math.max(row.runTo, row.etaTo)
  const cls = [
    'bar',
    running ? 'is-running' : '',
    job.conclusion === 'success' ? 'is-success' : '',
    isFailedConclusion(job.conclusion) ? 'is-failed' : '',
    job.conclusion === 'cancelled' ? 'is-cancelled' : '',
    row.critical ? 'is-critical' : '',
  ]
    .filter(Boolean)
    .join(' ')
  return (
    <>
      {queue}
      <span className={cls} style={place(chart, row.runFrom, row.runTo)}>
        {steps.map((s) => (
          <span key={s.number} className={`seg kind-${s.kind}`} style={{ flexGrow: s.duration_s / total }} />
        ))}
      </span>
      {row.etaTo > row.runTo ? <span className="bar-eta" style={place(chart, row.runTo, row.etaTo)} /> : null}
      <span className="bar-label mono" style={place(chart, row.runFrom, end)} aria-hidden>
        {duration(dur)}
      </span>
      <Readout chart={chart} from={row.runFrom} to={end} text={text} />
    </>
  )
}

const GroupTrack = ({
  span,
  chart,
  text,
  failed,
}: {
  span: Span | null
  chart: Chart
  text: string
  failed: boolean
}) => {
  if (!span) return <span className="bar-note">no shard started</span>
  const end = Math.max(span.to, span.etaTo)
  return (
    <>
      <span
        className={`bar is-group${span.critical ? ' is-critical' : ''}${failed ? ' is-failed' : ''}`}
        style={place(chart, span.from, span.to)}
      />
      <span className="bar-label mono" style={place(chart, span.from, end)} aria-hidden>
        {duration(span.to - span.from)}
      </span>
      <Readout chart={chart} from={span.from} to={end} text={text} />
    </>
  )
}

type RowsProps = {
  view: RunView
  chart: Chart
  withQueue: boolean
  drift: number
  wall: number
  selected: number | null
  tabStop: string | null
  onSelect: (id: number) => void
  onSteps: (id: number) => void
  onGroup: (entry: GroupEntry) => void
  onRow: (key: string) => void
}

const Queue = ({ s, skipped }: { s: number; skipped?: boolean }) => (
  <span className="tl-queue mono">{s > 0 && !skipped ? duration(s) : '–'}</span>
)

const GroupRow = ({
  entry,
  p,
}: {
  entry: GroupEntry
  p: Pick<RowsProps, 'chart' | 'withQueue' | 'tabStop' | 'onGroup' | 'onRow'>
}) => {
  const { lane, open, span } = entry
  const look = groupLook(lane.jobs)
  const text = `${lane.jobs.length} shards · slowest ${duration(entry.slowest_s)}${lane.ratio !== undefined ? ` · ${ratio(lane.ratio)} the mean` : ''}`
  return (
    <div className={`tl-row is-group${entry.laneStart ? ' is-lane-start' : ''}`}>
      <button
        type="button"
        className="tl-expand tl-toggle row-link"
        data-tl-focus
        data-tl-key={entry.key}
        data-tl-open={open}
        tabIndex={p.tabStop === entry.key ? 0 : -1}
        aria-expanded={open}
        aria-label={`${lane.label}, ${lane.jobs.length} shards. ${text}`}
        onClick={() => p.onGroup(entry)}
        onFocus={() => p.onRow(entry.key)}
      >
        <Caret open={open} />
      </button>
      <Tooltip
        title={lane.label}
        description={
          lane.ratio !== undefined && !lane.balanced
            ? 'The slowest shard takes more than 1.25 times the average.'
            : undefined
        }
      >
        {(bind) => (
          <span {...bind} className="tl-pick is-static">
            <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
            <span className="tl-label">{lane.label}</span>
            <span className="count-pill mono">{lane.jobs.length}</span>
            {lane.ratio !== undefined && !lane.balanced ? (
              <span className="ratio is-bad">{ratio(lane.ratio)}</span>
            ) : null}
          </span>
        )}
      </Tooltip>
      {p.withQueue ? null : <Queue s={entry.queue_s} />}
      <span className="bar-track">
        <GroupTrack span={span} chart={p.chart} text={text} failed={isFailedConclusion(look.conclusion)} />
      </span>
    </div>
  )
}

const JobRowView = ({ entry, p }: { entry: JobEntry; p: RowsProps }) => {
  const { job, row } = entry
  const picked = job.id === p.selected
  const key = entry.key
  const look = statusLook(job.status, job.conclusion)
  const text = readout(row, p.drift, p.wall)
  const label = entry.nested ? `shard ${job.index ?? ''}`.trim() : job.name
  const cls = [
    'tl-row',
    picked ? 'is-selected' : '',
    row.kind === 'ran' ? '' : 'is-idle',
    row.kind === 'waiting' ? 'is-waiting' : '',
    entry.nested ? 'is-nested' : '',
    row.critical ? 'is-critical' : '',
    isFailedConclusion(job.conclusion) ? 'is-failed' : '',
    entry.laneStart ? 'is-lane-start' : '',
  ]
    .filter(Boolean)
    .join(' ')
  return (
    <div className={cls}>
      {entry.expandable ? (
        <button
          type="button"
          className="tl-expand"
          tabIndex={-1}
          aria-expanded={entry.expanded}
          aria-label={`Steps of ${job.name}`}
          onClick={() => p.onSteps(job.id)}
        >
          <Caret open={entry.expanded} />
        </button>
      ) : (
        <span className="tl-expand is-none" aria-hidden />
      )}
      <Tooltip title={job.name} description={row.critical ? 'On the critical path' : undefined}>
        {(bind) => (
          <button
            type="button"
            {...bind}
            className="tl-pick row-link"
            data-tl-focus
            data-tl-key={key}
            data-tl-open={entry.expandable ? entry.expanded : undefined}
            tabIndex={p.tabStop === key ? 0 : -1}
            aria-pressed={picked}
            aria-controls={picked ? 'job-detail' : undefined}
            aria-label={`${job.name}: ${look.label}. ${text}${row.critical ? '. On the critical path' : ''}`}
            aria-describedby={undefined}
            onClick={() => p.onSelect(job.id)}
            onFocus={(e) => {
              bind.onFocus(e)
              p.onRow(key)
            }}
          >
            <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
            <span className="tl-label">{label}</span>
            {row.critical ? <span className="crit" aria-hidden /> : null}
          </button>
        )}
      </Tooltip>
      {p.withQueue ? null : <Queue s={row.queue_s} skipped={row.kind === 'skipped'} />}
      <span className="bar-track">
        <JobTrack row={row} chart={p.chart} withQueue={p.withQueue} drift={p.drift} text={text} />
      </span>
    </div>
  )
}

const StepRow = ({ entry, p }: { entry: StepEntry; p: RowsProps }) => {
  const { job, bar } = entry
  const run = { repo: p.view.run.repo, id: p.view.run.id, attempt: p.view.run.attempt }
  const label = stepLabel(bar.name)
  const dur = bar.to - bar.from
  return (
    <div className="tl-row is-step">
      <span className="tl-expand is-none" aria-hidden />
      <Tooltip title={label.full}>
        {(bind) => (
          <RouteLink
            {...bind}
            className="tl-pick row-link"
            to={runHref(run, { tab: 'jobs', job: job.id, step: bar.number, pane: 'logs' })}
            data-tl-focus
            data-tl-key={entry.key}
            tabIndex={p.tabStop === entry.key ? 0 : -1}
            aria-label={`Step ${bar.number}, ${label.full}: ${duration(dur)}. Open its log`}
            aria-describedby={undefined}
            onFocus={(e) => {
              bind.onFocus(e)
              p.onRow(entry.key)
            }}
          >
            <i className={`kind-dot kind-${bar.kind}`} aria-hidden />
            <span className="tl-label">{label.text}</span>
          </RouteLink>
        )}
      </Tooltip>
      {p.withQueue ? null : <span className="tl-queue" />}
      <span className="bar-track">
        <span
          className={`bar is-step kind-${bar.kind}${bar.conclusion === 'failure' ? ' is-failed' : ''}`}
          style={place(p.chart, bar.from, bar.to)}
        />
        <span className="bar-label mono" style={place(p.chart, bar.from, bar.to)} aria-hidden>
          {duration(dur)}
        </span>
      </span>
    </div>
  )
}

const Row = ({ entry, p }: { entry: Entry; p: RowsProps }) => {
  if (entry.type === 'group') return <GroupRow entry={entry} p={p} />
  if (entry.type === 'job') return <JobRowView entry={entry} p={p} />
  return <StepRow entry={entry} p={p} />
}

const Legend = ({ critical }: { critical: boolean }) => (
  <>
    <ul className="legend" aria-label="Step colours">
      {KINDS.map((k) => (
        <li key={k}>
          <i className={`swatch kind-${k}`} />
          {k}
        </li>
      ))}
    </ul>
    <ul className="legend" aria-label="Bar states">
      <li>
        <i className="swatch swatch-queue" />
        queued
      </li>
      <li>
        <i className="swatch swatch-fail" />
        failed
      </li>
      <li>
        <i className="swatch swatch-cancel" />
        cancelled
      </li>
      <li>
        <i className="swatch swatch-run" />
        running
      </li>
      <li>
        <i className="swatch swatch-eta" />
        estimated remaining
      </li>
      {critical ? (
        <li>
          <i className="swatch swatch-crit" />
          critical path
        </li>
      ) : null}
    </ul>
    <p className="tl-keys">
      <Kbd>↑</Kbd>
      <Kbd>↓</Kbd> move · <Kbd>→</Kbd> steps · <Kbd>Enter</Kbd> details · <Kbd>Esc</Kbd> close
    </p>
  </>
)

const move = (items: HTMLElement[], from: number, key: string): HTMLElement | undefined => {
  if (key === 'ArrowDown') return items[Math.min(items.length - 1, from + 1)]
  if (key === 'ArrowUp') return items[Math.max(0, from - 1)]
  if (key === 'Home') return items[0]
  if (key === 'End') return items[items.length - 1]
  return undefined
}

const onKeys = (e: KeyboardEvent<HTMLDivElement>) => {
  const target = e.target
  if (!(target instanceof HTMLElement) || !target.matches('[data-tl-focus]')) return
  if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
  const open = target.dataset['tlOpen']
  if ((e.key === 'ArrowRight' && open === 'false') || (e.key === 'ArrowLeft' && open === 'true')) {
    e.preventDefault()
    const toggle = target.matches('.tl-toggle')
      ? target
      : target.closest('.tl-row')?.querySelector<HTMLElement>('.tl-expand')
    toggle?.click()
    return
  }
  const items = [...e.currentTarget.querySelectorAll<HTMLElement>('[data-tl-focus]')]
  const next = move(items, items.indexOf(target), e.key)
  if (!next) return
  e.preventDefault()
  next.focus()
}

const revealSelected = (scroller: HTMLElement | null, id: number | null) => {
  if (!scroller || id === null) return
  const row = scroller.querySelector<HTMLElement>(`[data-tl-key="${jobKey(id)}"]`)
  if (!row) return
  const box = scroller.getBoundingClientRect()
  const rect = row.getBoundingClientRect()
  const head = parseFloat(getComputedStyle(scroller).scrollPaddingBlockStart) || 0
  if (rect.top >= box.top + head && rect.bottom <= box.bottom) return
  const top = scroller.scrollTop + rect.top - box.top - (scroller.clientHeight - rect.height) / 2
  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches
  scroller.scrollTo({ top: Math.max(0, top), behavior: reduce ? 'auto' : 'smooth' })
}

export type TimelineProps = {
  view: RunView
  drift: number
  selected: number | null
  onSelect: (id: number) => void
  withQueue: boolean
  onQueue: (on: boolean) => void
  title?: string
  actions?: ReactNode
  groups?: Groups
  onGroups?: (groups: Groups) => void
}

/** The jobs of a run on one time axis: matrix groups fold, a job opens its steps, a row opens the job detail, and the arrow keys move between rows. Its open groups live in the address of the run page unless `groups` holds them. */
export const Timeline = ({
  view,
  drift,
  selected,
  onSelect,
  withQueue,
  onQueue,
  title = 'Timeline',
  actions,
  groups: held,
  onGroups = writeGroups,
}: TimelineProps) => {
  const inAddress = groupsOf(useHash())
  const groups = held ?? inAddress
  const [steps, setSteps] = useState<ReadonlySet<number>>(NO_STEPS)
  const [remembered, setRemembered] = useState<string | null>(null)
  const chart = buildChart(view, drift, withQueue)
  const entries = entriesOf(chart, orderedLanes(chart, lanesOf(view)), { groups, selected, steps })
  const tabStop = tabStopOf(entries, remembered, selected)
  const count = (view.jobs ?? []).length
  const wall = wallOf(view, drift)
  const live = chart.now !== null
  const scroller = useRef<HTMLDivElement>(null)

  useEffect(
    function centreTheSelectedJob() {
      revealSelected(scroller.current, selected)
    },
    [selected, count],
  )

  const flipSteps = (id: number) =>
    setSteps((prev) => {
      const next = new Set(prev)
      if (!next.delete(id)) next.add(id)
      return next
    })
  const flip = (entry: GroupEntry) =>
    onGroups(flipGroup(groups, entry.lane.key, groupOpen(groups, entry.lane, selected)))

  return (
    <Cell
      id="timeline"
      title={title}
      size="fill"
      body="list"
      actions={
        <>
          <Switch label="Include queue" checked={withQueue} onChange={onQueue} />
          {actions}
        </>
      }
      meta={`${plural(count, 'job')} · ${duration(chart.span)} ${withQueue ? 'from the first queued job' : 'from the first start'}`}
      info="When each job ran, on one time axis. The bar is the job, coloured by what its steps did, a red ring marks a failure, a hatched bar was cancelled, and the black-outlined bars are the critical path: they set when the run ends. Queue time is the number left of the bar, or a grey lead segment when Include queue is on. Open a job's steps with its arrow, a matrix group with its row, and click a bar for the job detail."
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
      <p className="run-graph-context">
        <strong>{duration(wall)} wall time</strong>
        <span>Select a bar for details or expand a job to see its steps.</span>
      </p>
      {count === 0 ? (
        <div className="tl-empty">
          {view.run.status === 'completed' ? (
            <Empty title="No jobs">This run ended before a job started.</Empty>
          ) : (
            <Empty title="No jobs yet">GitHub reports the jobs of a run a moment after it starts.</Empty>
          )}
        </div>
      ) : (
        <div className="tl-frame">
          <div className="tl-scroll" ref={scroller}>
            <div
              className={`timeline${withQueue ? '' : ' has-qcol'}${chart.critical ? ' has-critical' : ''}${live ? ' is-live' : ''}`}
            >
              <div className="tl-axis" aria-hidden>
                {withQueue ? null : <span className="tl-queue-head">Queue</span>}
                <div className="tl-ticks">
                  {chart.ticks.map((t, i) => (
                    <span key={t} className={i % 2 === 1 ? 'is-minor' : undefined} style={at(frac(chart, t))}>
                      {tickLabel(t)}
                    </span>
                  ))}
                </div>
              </div>
              <div
                className="tl-body"
                role="group"
                aria-label="Jobs on a shared time axis"
                onKeyDown={onKeys}
              >
                <div className="tl-grid" aria-hidden>
                  {chart.ticks.map((t) => (
                    <span key={t} className="tl-line" style={at(frac(chart, t))} />
                  ))}
                  {chart.now !== null ? <span className="tl-now" style={at(frac(chart, chart.now))} /> : null}
                </div>
                {entries.map((entry) => (
                  <Row
                    key={entry.key}
                    entry={entry}
                    p={{
                      view,
                      chart,
                      withQueue,
                      drift,
                      wall,
                      selected,
                      tabStop,
                      onSelect,
                      onSteps: flipSteps,
                      onGroup: flip,
                      onRow: setRemembered,
                    }}
                  />
                ))}
              </div>
            </div>
          </div>
          <Legend critical={chart.critical} />
        </div>
      )}
    </Cell>
  )
}
