import { useState } from 'react'
import { useRunQuery } from '../../api/api'
import { duration, plural, signedDuration } from '../../lib/format'
import { useNow } from '../../lib/now'
import { stepLabel } from '../../model/read'
import type { RunView } from '../../model/types'
import {
  Badge,
  Cell,
  Empty,
  Note,
  RetryButton,
  Segmented,
  Skeleton,
  StatusIcon,
  Table,
  Td,
  Th,
  Tip,
} from '../../ui'
import { BarAxis, share, ticksOf } from './bars'
import { Caret } from './Caret'
import { compareRuns, isClear, orderedJobs, type JobDiff, type Order, type StepDiff } from './compare'
import { compareWords } from './compareWords'
import './compare.css'

type Row = JobDiff | StepDiff

const TITLE = 'What changed'

const INFO =
  'Every "Run again" makes a new attempt of the same run, with the same code. Each job has one bar for each of the two attempts, on one scale. Open a job to compare its steps; their bars show how much of the job each one took. A change in grey is too small to mean something.'

const orderOptions: { value: Order; label: string }[] = [
  { value: 'change', label: 'Biggest change' },
  { value: 'run', label: 'Run order' },
]

type Shown = { a: number; b: number; span: number }

type TimeProps = { of: 'was' | 'is'; item: Row['a']; seconds: number | undefined; kept: boolean }

const Took = ({ item, seconds, kept }: Omit<TimeProps, 'of'>) => {
  if (kept) return <span className="cmp-kept">not run again</span>
  if (!item) return '–'
  return (
    <>
      <StatusIcon status={item.status} conclusion={item.conclusion} size={14} />
      {duration(seconds)}
    </>
  )
}

const Time = ({ of, ...took }: TimeProps) => (
  <Td className={`col-num mono cmp-${of}`}>
    <span className={`swatch cmp-fill-${of}`} aria-hidden />
    <Took {...took} />
  </Td>
)

const Waited = ({ row }: { row: JobDiff }) => {
  const waits = [row.queueA, row.queueB].filter((s) => s !== undefined)
  if (waits.length === 0) return null
  return (
    <>
      <span className="cmp-word">waited </span>
      {waits.map((s) => duration(s)).join(' → ')}
    </>
  )
}

const changeText = ({ delta }: Row): string => {
  if (delta === undefined) return '–'
  return delta === 0 ? 'same' : signedDuration(delta)
}

const changeClass = (row: Row): string => {
  if (row.delta === undefined || !isClear(row)) return 'muted'
  return row.delta > 0 ? 'is-slower' : 'is-faster'
}

const Measures = ({ row, span }: { row: Row; span: number }) => (
  <>
    <Time of="was" item={row.a} seconds={row.secondsA} kept={'keptA' in row && row.keptA} />
    <Time of="is" item={row.b} seconds={row.secondsB} kept={'keptB' in row && row.keptB} />
    <Td className="cmp-bars">
      <span className="cmp-track bar-track" aria-hidden>
        {row.secondsA ? (
          <span className="cmp-bar cmp-fill-was" style={{ inlineSize: share(row.secondsA, span) }} />
        ) : null}
        {row.secondsB ? (
          <span className="cmp-bar cmp-fill-is" style={{ inlineSize: share(row.secondsB, span) }} />
        ) : null}
      </span>
    </Td>
    <Td className="col-num mono cmp-change">
      <span className={changeClass(row)}>{changeText(row)}</span>
    </Td>
    <Td className="col-num mono muted cmp-waited">{'steps' in row ? <Waited row={row} /> : null}</Td>
  </>
)

const Remark = ({ row, shown }: { row: Row; shown: Shown }) => {
  if (!row.a || !row.b) return <Badge tone="neutral">{`Only in attempt ${row.a ? shown.a : shown.b}`}</Badge>
  if (!('passedOnly' in row) || !row.passedOnly || !row.flaky) return null
  return (
    <Tip tip={`The code was the same, and it passed only in attempt ${shown[row.passedOnly]}.`}>
      <Badge tone="warn">Flaky</Badge>
    </Tip>
  )
}

const JobRows = ({ job, shown }: { job: JobDiff; shown: Shown }) => {
  const [open, setOpen] = useState(false)
  const span = Math.max(job.secondsA ?? 0, job.secondsB ?? 0)
  return (
    <tbody className="cmp-group">
      <tr className={open ? 'cmp-job is-open' : 'cmp-job'}>
        <Td className="cmp-name">
          {job.steps.length > 0 ? (
            <button
              type="button"
              className="cmp-toggle row-link"
              aria-expanded={open}
              onClick={() => setOpen(!open)}
            >
              <Caret open={open} />
              <span className="cmp-title">{job.name}</span>
            </button>
          ) : (
            <span className="cmp-title">{job.name}</span>
          )}
          <Remark row={job} shown={shown} />
        </Td>
        <Measures row={job} span={shown.span} />
      </tr>
      {open
        ? job.steps.map((step) => (
            <tr className="cmp-step" key={step.key}>
              <Td className="cmp-name">
                <span className="visually-hidden">{job.name}, step </span>
                <span className="cmp-title">{stepLabel(step.name).text}</span>
                <Remark row={step} shown={shown} />
              </Td>
              <Measures row={step} span={span} />
            </tr>
          ))
        : null}
    </tbody>
  )
}

/** What a second attempt of a run changed: the answer in words, then every job with a bar for each attempt on one scale, the biggest change first. */
export const Comparison = ({ a, b, now }: { a: RunView; b: RunView; now: number }) => {
  const [order, setOrder] = useState<Order>('change')
  const diff = compareRuns(a, b, now)
  const rows = orderedJobs(diff.jobs, order)
  const span = Math.max(0, ...rows.flatMap((j) => [j.secondsA ?? 0, j.secondsB ?? 0]))
  const shown = { a: a.run.attempt, b: b.run.attempt, span }
  return (
    <Cell
      size="fill"
      title={TITLE}
      meta={plural(rows.length, 'job')}
      info={INFO}
      actions={
        rows.length > 1 ? (
          <Segmented label="Sort jobs" options={orderOptions} value={order} onChange={setOrder} />
        ) : null
      }
    >
      <p className="cmp-words">{compareWords(a, b, diff)}</p>
      {rows.length > 0 ? (
        <div className="cmp-scale" style={ticksOf(span)}>
          <p className="cmp-legend" aria-hidden>
            <span className="swatch cmp-fill-was" /> Attempt {shown.a}
            <span className="swatch cmp-fill-is" /> Attempt {shown.b}
          </p>
          <Table label="Jobs and steps in both attempts" stack sticky className="cmp-table">
            <thead>
              <tr>
                <Th>Job</Th>
                <Th num>
                  <span className="swatch cmp-fill-was" aria-hidden />
                  Attempt {shown.a}
                </Th>
                <Th num>
                  <span className="swatch cmp-fill-is" aria-hidden />
                  Attempt {shown.b}
                </Th>
                <Th>
                  <span className="visually-hidden">Duration</span>
                  <BarAxis span={span} />
                </Th>
                <Th num>Change</Th>
                <Th num tip="How long the job waited for a machine in each attempt.">
                  Waited
                </Th>
              </tr>
            </thead>
            {rows.map((job) => (
              <JobRows key={job.key} job={job} shown={shown} />
            ))}
          </Table>
        </div>
      ) : null}
    </Cell>
  )
}

const Loaded = ({ view, baseline }: { view: RunView; baseline: number }) => {
  const {
    currentData: a,
    isError,
    error,
    refetch,
  } = useRunQuery(
    { repo: view.run.repo, id: view.run.id, attempt: baseline },
    { refetchOnMountOrArgChange: true },
  )
  const now = useNow(a?.run.status === 'completed' && view.run.status === 'completed' ? null : 1000)
  if ((!a && isError) || (a && a.run.attempt !== baseline))
    return (
      <Cell title={TITLE} size="fill">
        <Note tone="warn" action={<RetryButton error={error} onRetry={() => void refetch()} />}>
          Attempt {baseline} could not be read.
        </Note>
      </Cell>
    )
  if (!a) return <Reading />
  return <Comparison key={baseline} a={a} b={view} now={now} />
}

const Reading = () => (
  <Cell title={TITLE} size="fill">
    <Skeleton lines={6} />
  </Cell>
)

type CompareProps = { view: RunView; baseline: number | undefined; reading: boolean }

/** The run against another attempt of it, `baseline`; without one it says what a second attempt would show. */
export const Compare = ({ view, baseline, reading }: CompareProps) => {
  if (baseline) return <Loaded view={view} baseline={baseline} />
  return reading ? (
    <Reading />
  ) : (
    <Cell title={TITLE} size="fill">
      <Empty title="This run has one attempt">
        When it runs again, this view shows which jobs passed only once and how much longer or shorter each
        one took.
      </Empty>
    </Cell>
  )
}
