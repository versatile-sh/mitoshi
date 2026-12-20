import { useState } from 'react'
import { useRunQuery } from '../../api/api'
import { duration, signedDuration } from '../../lib/format'
import { useNow } from '../../lib/now'
import type { RunView } from '../../model/types'
import {
  Button,
  Cell,
  Empty,
  Note,
  Segmented,
  Skeleton,
  StatusIcon,
  statusLook,
  Table,
  Td,
  Th,
} from '../../ui'
import { Caret } from './Caret'
import { compareRuns, orderedJobs, type Order, type JobDiff, type StepDiff } from './compare'
import './compare.css'

type Row = JobDiff | StepDiff

const orderOptions: { value: Order; label: string }[] = [
  { value: 'run', label: 'Run order' },
  { value: 'slower', label: 'Slower first' },
  { value: 'faster', label: 'Faster first' },
]

const outcome = (item: Row['a']) => {
  if (!item) return undefined
  if (item.status === 'waiting') return 'Waiting'
  if (item.conclusion === 'neutral') return 'Neutral'
  return statusLook(item.status, item.conclusion).label
}

const Time = ({ item, seconds }: { item: Row['a']; seconds: number | undefined }) =>
  item ? (
    <span className="cmp-time">
      <StatusIcon status={item.status} conclusion={item.conclusion} size={14} />
      {duration(seconds)}
    </span>
  ) : (
    <>–</>
  )

type Labels = { from: string; to: string; span: number }

const Measures = ({ row, labels }: { row: Row; labels: Labels }) => {
  const { from, to, span } = labels
  const { a, b, secondsA, secondsB, delta } = row
  const finished = a?.status === 'completed' && b?.status === 'completed'
  return (
    <>
      <Td className="col-num mono" label={from}>
        <Time item={a} seconds={secondsA} />
      </Td>
      <Td className="col-num mono" label={to}>
        <Time item={b} seconds={secondsB} />
      </Td>
      <Td className="cmp-plot col-main">
        <span className="cmp-bars" aria-hidden="true">
          <span style={{ transform: `scaleX(${Math.min(1, (secondsA ?? 0) / span)})` }} />
          <span style={{ transform: `scaleX(${Math.min(1, (secondsB ?? 0) / span)})` }} />
        </span>
      </Td>
      <Td className="col-num mono" label="Change">
        <span className={finished && delta ? (delta > 0 ? 'delta is-worse' : 'delta is-better') : undefined}>
          {delta === undefined ? '–' : signedDuration(delta)}
        </span>
      </Td>
      <Td className="col-num mono muted" label="Queue">
        {'steps' in row ? `${duration(row.queueA)} → ${duration(row.queueB)}` : null}
      </Td>
    </>
  )
}

const Name = ({ row, labels }: { row: Row; labels: Labels }) => {
  const before = outcome(row.a)
  const after = outcome(row.b)
  const change = !row.a
    ? `Only ${labels.to}`
    : !row.b
      ? `Only ${labels.from}`
      : before === after
        ? null
        : `${before} → ${after}`
  return (
    <span className="cmp-name">
      {row.name}
      {change ? <span className="row-meta">{change}</span> : null}
    </span>
  )
}

const JobRows = ({ job, labels }: { job: JobDiff; labels: Labels }) => {
  const [open, setOpen] = useState(false)
  return (
    <tbody className="cmp-group">
      <tr className={open ? 'cmp-job is-open' : 'cmp-job'}>
        <Td className="col-main">
          {job.steps.length ? (
            <button
              type="button"
              className="cmp-toggle row-link"
              aria-expanded={open}
              onClick={() => setOpen(!open)}
            >
              <Caret open={open} />
              <Name row={job} labels={labels} />
              <span className="count-pill">
                {job.steps.length}
                <span className="visually-hidden"> steps</span>
              </span>
            </button>
          ) : (
            <Name row={job} labels={labels} />
          )}
        </Td>
        <Measures row={job} labels={labels} />
      </tr>
      {open
        ? job.steps.map((step) => (
            <tr className="cmp-step" key={step.key}>
              <Td className="col-main">
                <span className="visually-hidden">{job.name} step </span>
                <Name row={step} labels={labels} />
              </Td>
              <Measures row={step} labels={labels} />
            </tr>
          ))
        : null}
    </tbody>
  )
}

/** A shared duration scale keeps each job and its steps aligned across attempts. */
export const Comparison = ({ a, b, now }: { a: RunView; b: RunView; now: number }) => {
  const [order, setOrder] = useState<Order>('run')
  const diff = compareRuns(a, b, now)
  const labels = {
    from: `#${a.run.attempt}`,
    to: `#${b.run.attempt}`,
    span: diff.jobs.reduce((max, j) => Math.max(max, j.secondsA ?? 0, j.secondsB ?? 0), 1),
  }
  const rows = orderedJobs(diff.jobs, order)
  const live = a.run.status !== 'completed' || b.run.status !== 'completed'
  return (
    <>
      <div className="cmp-summary">
        <span>
          Wall time{' '}
          <strong className="mono">
            {duration(diff.wallA)} → {duration(diff.wallB)}
          </strong>{' '}
          <span className="mono muted">
            ({signedDuration(Math.round(diff.wallB) - Math.round(diff.wallA))})
          </span>
        </span>
        <span>
          <strong>{diff.faster}</strong> faster
        </span>
        <span>
          <strong>{diff.slower}</strong> slower
        </span>
        <span>
          <strong>{diff.fixed}</strong> fixed
        </span>
        <span>
          <strong>{diff.broken}</strong> broken
        </span>
        {live ? <span className="muted">Counts include finished jobs only</span> : null}
      </div>
      <Cell
        actions={
          rows.length > 1 ? (
            <Segmented label="Sort jobs" options={orderOptions} value={order} onChange={setOrder} />
          ) : null
        }
        size="l"
        span="full"
        title="Job changes"
        meta={`${labels.from} → ${labels.to}`}
        info={`The upper bar is ${labels.from}, the lower bar is ${labels.to}. All bars share a duration scale. Change is the second duration minus the first. Open a job to compare steps.`}
      >
        {rows.length ? (
          <Table label="Job and step changes" stack sticky className="cmp-table">
            <thead>
              <tr>
                <Th>Job / step</Th>
                <Th num>{labels.from}</Th>
                <Th num>{labels.to}</Th>
                <Th>Duration</Th>
                <Th num>Change</Th>
                <Th num>Queue</Th>
              </tr>
            </thead>
            {rows.map((job) => (
              <JobRows key={job.key} job={job} labels={labels} />
            ))}
          </Table>
        ) : (
          <Empty title="No jobs in either attempt" />
        )}
      </Cell>
    </>
  )
}

/** Loads the baseline independently so changing it never shows the previous pair under new labels. */
export const Compare = ({ view, baseline }: { view: RunView; baseline: number }) => {
  const {
    currentData: a,
    isError,
    refetch,
  } = useRunQuery(
    { repo: view.run.repo, id: view.run.id, attempt: baseline },
    { refetchOnMountOrArgChange: true },
  )
  const now = useNow(a?.run.status === 'completed' && view.run.status === 'completed' ? null : 1000)
  if ((!a && isError) || (a && a.run.attempt !== baseline))
    return (
      <Note tone="warn" action={<Button onClick={() => void refetch()}>Retry</Button>}>
        Could not load attempt #{baseline}.
      </Note>
    )
  if (!a)
    return (
      <Cell title="Job changes" size="l">
        <Skeleton lines={6} />
      </Cell>
    )
  return <Comparison key={baseline} a={a} b={view} now={now} />
}
