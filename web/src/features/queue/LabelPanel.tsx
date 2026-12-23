import { useMemo, type ReactNode } from 'react'
import { RankBars, TimeSeries } from '../../lib/chart'
import { exact } from '../../lib/chart/forms/exact'
import { dateTime, duration, plural } from '../../lib/format'
import type { QueueReport } from '../../model/types'
import { Cell, ErrorState, Segmented, Skeleton } from '../../ui'
import { Fact } from '../fleet/Fact'
import { NothingFound } from '../performance/NothingFound'
import { readSampled, seenJobs } from '../performance/reads'
import { aroundNeed, needed, targetName, targets, type Capacity, type QueuePlan } from './plan'
import { answerOf, jobsOf, kindName, readLine, runnersOf, spreadOf, type LabelWait } from './waits'
import '../fleet/openRow.css'
import '../performance/performance.css'
import './queue.css'

const SHOWN = 8

const targetOptions = targets.map((t) => ({ value: String(t), label: targetName(t) }))

const Part = ({ name, tools, children }: { name: string; tools?: ReactNode; children: ReactNode }) => (
  <section className="queue-part">
    <div className="queue-part-head">
      <h3>{name}</h3>
      {tools}
    </div>
    {children}
  </section>
)

const Load = ({ wait, report }: { wait: LabelWait; report: QueueReport }) => {
  const { load, capacity } = wait
  const { since, until, bucket_s: step } = report.saturation
  const axis = useMemo(() => ({ from: Date.parse(since), to: Date.parse(until) }), [since, until])
  if (!load) return <p className="muted">When its jobs ran is not known.</p>
  return (
    <TimeSeries
      label={`Jobs of ${load.label} running and waiting over time`}
      axis={axis}
      size={step * 1000}
      form="stack"
      kind="count"
      series={[
        { key: 'running', label: 'Running', color: 'var(--running)', values: load.running },
        { key: 'waiting', label: 'Waiting', color: 'var(--chart-queue)', values: load.waiting },
      ]}
      limit={
        capacity?.source === 'online' && capacity.now
          ? { value: capacity.now, label: 'Machines online' }
          : undefined
      }
    />
  )
}

const noteOf = (machines: number, { now }: Capacity, need: number | null): string =>
  [machines === need ? 'enough' : '', machines === now ? 'today' : ''].filter(Boolean).join(', ')

const Curve = ({ c, target }: { c: Capacity; target: number }) => {
  const need = needed(c, target)
  return (
    <RankBars
      label={`Wait of the slowest 5% of ${c.label} by number of machines`}
      kind="seconds"
      rows={aroundNeed(c, target, SHOWN).map((p) => ({
        id: String(p.runners),
        label: plural(p.runners, 'machine'),
        value: p.p95,
        note: noteOf(p.runners, c, need),
        color: need !== null && p.runners >= need ? 'var(--accent)' : 'var(--chart-queue)',
      }))}
    />
  )
}

const replayedLine = (plan: QueuePlan, c: Capacity): string =>
  [
    `Worked out from ${jobsOf(c.jobs)} since ${dateTime(Date.parse(plan.since))}: the same jobs, in the order they came, on fewer or more machines.`,
    c.measuredP95 === null ? '' : `Their slowest 5% waited ${duration(c.measuredP95)} or more.`,
    c.startS > 0 ? `${duration(c.startS)} of each wait is the start of a free machine.` : '',
  ]
    .filter(Boolean)
    .join(' ')

type OpenLabelProps = {
  wait: LabelWait
  report: QueueReport
  plan: QueuePlan | undefined
  planError: unknown
  onRetry: () => void
  target: number
  onTarget: (target: number) => void
}

const OpenLabel = (p: OpenLabelProps) => {
  const { wait, report, plan, planError, onRetry, target, onTarget } = p
  const { group: g, capacity, load } = wait
  const runners = load ? runnersOf(load, report) : null
  return (
    <Cell
      id="queue-label"
      size="fill"
      title={g.label}
      meta={`${kindName(g.kind)}, ${jobsOf(g.jobs)}`}
      info="The runner that is chosen in the list. When a range holds too many runs to read them all, the charts begin where no run is missing any more. For runners that GitHub hosts, the number of machines is how many of these jobs may run at once."
      data={{ ...g, load, capacity }}
    >
      <div className="queue-label">
        <dl className="open-facts">
          <Fact name="Waited">{`${spreadOf(g.wait_p50_s, g.wait_p95_s)}, ${duration(g.wait_max_s)} at most`}</Fact>
          <Fact name="Job time">{spreadOf(g.exec_p50_s, g.exec_p95_s)}</Fact>
          {load ? (
            <Fact name="At once">{`${exact('count', load.peak_running)} running and ${exact('count', load.peak_waiting)} waiting at most`}</Fact>
          ) : null}
          {runners ? <Fact name="Machines">{runners}</Fact> : null}
        </dl>
        <Part
          name="Running and waiting"
          tools={
            report.coverage.truncated ? (
              <span className="muted">{`since ${dateTime(Date.parse(report.saturation.since))}`}</span>
            ) : null
          }
        >
          <Load wait={wait} report={report} />
        </Part>
        <Part
          name="Wait of the slowest 5% by number of machines"
          tools={
            <Segmented
              label="Longest wait you accept for 95 of 100 jobs"
              value={String(target)}
              options={targetOptions}
              onChange={(v) => onTarget(Number(v))}
            />
          }
        >
          {planError !== undefined && !plan ? (
            <ErrorState error={planError} onRetry={onRetry} />
          ) : !plan ? (
            <Skeleton lines={5} />
          ) : capacity ? (
            <>
              <p className="queue-answer">{answerOf(capacity, target)}</p>
              <Curve c={capacity} target={target} />
              <p className="pf-note">{replayedLine(plan, capacity)}</p>
            </>
          ) : (
            <p className="muted">Too few of its jobs were read to say how many machines would be enough.</p>
          )}
        </Part>
      </div>
    </Cell>
  )
}

export type LabelPanelProps = Omit<OpenLabelProps, 'wait' | 'report'> & {
  wait: LabelWait | undefined
  report: QueueReport | undefined
  loading: boolean
}

/** One runner: its load over the range, and the wait its jobs would have had with fewer or more machines. */
export const LabelPanel = ({ wait, report, loading, ...rest }: LabelPanelProps) =>
  wait && report && !loading ? (
    <OpenLabel wait={wait} report={report} {...rest} />
  ) : (
    <Cell id="queue-label" size="fill" title="Running and waiting">
      {loading || !report ? (
        <Skeleton lines={8} />
      ) : (
        <NothingFound
          title="No started job in this range"
          why="What ran and what waited is drawn here once jobs ran inside the selected time range."
          seen={{ ...seenJobs(readSampled(report.coverage)), missing: readLine(report.coverage) }}
        />
      )}
    </Cell>
  )
