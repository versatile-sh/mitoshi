import { memo, useMemo, type MouseEvent } from 'react'
import { usePlace } from '../../app/route'
import { useRunAnnotationsQuery, notesOf, type RunAnnotations } from './runExtrasApi'
import { duration, plural } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { Badge, Cell, Empty, Icon, ShareBar, StatusIcon, Tip, Tooltip, statusLook } from '../../ui'
import { inRun } from '../context/target'
import type { Attempt } from './attempts'
import { Caret } from './Caret'
import { longerThan } from './insight'
import { nameInLane } from './jobFacts'
import './parts.css'
import {
  didRun,
  groupLook,
  isFailed,
  isKept,
  isWaiting,
  jobDuration,
  jobs,
  lanes,
  queueOf,
  shareOfRun,
  wallOf,
  type Lane,
} from './derive'
import { flipInAddress, groupOpen, groupsOf } from './groups'
import { asItRan, earlierJobs, fromEarlier } from './kept'
import { runTabLabel } from './tabs'

export type JobsListProps = {
  id: string
  view: RunView
  attempts: readonly Attempt[]
  drift: number
  selected: number | null
  onSelect: (id: number) => void
}

type Cols = { queue: number; time: string; share: number; skipped: boolean }

const steady = (share: number): number => (share > 0 ? Math.max(0.1, Math.round(share)) : 0)

const colsOf = (members: JobView[], wall: number, d: number): Cols => {
  const ran = members.filter(didRun)
  const slowest = ran.reduce<JobView | null>(
    (a, j) => (a && jobDuration(a, d) >= jobDuration(j, d) ? a : j),
    null,
  )
  const waiting = members.length > 0 && members.every(isWaiting)
  return {
    queue: Math.max(0, ...members.map((j) => queueOf(j, d))),
    time: slowest
      ? duration(jobDuration(slowest, d))
      : waiting
        ? 'waiting'
        : members.every((j) => j.conclusion === 'skipped')
          ? 'skipped'
          : '–',
    share: slowest ? steady(shareOfRun(slowest, wall, d)) : 0,
    skipped: ran.length === 0,
  }
}

const colsOfKept = (members: JobView[]): Cols => ({ ...colsOf(members, 0, 0), skipped: true })

const Cells = ({ queue, time, share, skipped }: Cols) => (
  <>
    <span className="jc-q mono">{queue > 0 ? duration(queue) : '–'}</span>
    <span className={`jc-t mono${skipped ? ' is-muted' : ''}`}>{time}</span>
    <span className="jc-s">
      <ShareBar value={share} />
    </span>
  </>
)

const NoteCount = ({ n }: { n: number }) =>
  n > 0 ? (
    <span className="job-notes-count mono" role="img" aria-label={plural(n, 'annotation')}>
      <Icon name="alert" size={12} /> {n}
    </span>
  ) : null

const countOf = (data: RunAnnotations | undefined, id: number): number => notesOf(data, id)?.count ?? 0

const TOLD_BY_ICON: ReadonlySet<string> = new Set([
  'success',
  'failure',
  'skipped',
  'in_progress',
  'queued',
  'completed',
])

const outcomeOf = (job: JobView): string =>
  TOLD_BY_ICON.has(job.conclusion || job.status) ? '' : statusLook(job.status, job.conclusion).label

/** How many jobs of this attempt ended while some still go on, how many failed, and how long it took. The tab counts them all. */
export const jobsMeta = (view: RunView, wall: number): string => {
  const all = jobs(view)
  const done = all.filter((j) => j.status === 'completed').length
  const failed = all.filter(isFailed).length
  const over = view.run.status === 'completed'
  return [
    done === all.length ? '' : `${done} of ${plural(all.length, 'job')} done`,
    failed > 0 ? `${failed} failed` : '',
    wall > 0 ? `${over ? 'took' : 'running for'} ${duration(wall)}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

type JobRowProps = Cols & {
  job: JobView
  label: string
  idle: boolean
  selected: boolean
  notes: number
}

const JobRow = memo(({ job, label, idle, selected, notes, ...cols }: JobRowProps) => (
  <Tooltip
    title={job.name}
    description={job.critical ? 'On the longest path: the run ends when these jobs end' : undefined}
    whenCut={label === job.name && !job.critical}
  >
    {(bind) => (
      <button
        type="button"
        {...bind}
        className={`job-row${selected ? ' is-selected' : ''}${idle ? ' is-idle' : ''}`}
        data-context={inRun({ job: job.id })}
        data-job={job.id}
        aria-pressed={selected}
      >
        <span className="job-name">
          <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
          <span className="job-label clip">{label}</span>
          {outcomeOf(job) ? <span className="job-outcome">{outcomeOf(job)}</span> : null}
          {job.critical ? (
            <span className="job-critical">
              <span className="crit" />
              <span>longest path</span>
            </span>
          ) : null}
          <NoteCount n={notes} />
        </span>
        <Cells {...cols} />
      </button>
    )}
  </Tooltip>
))
JobRow.displayName = 'JobRow'

/** What the row of a group stands for, in words: a job split into parts, or one that ran several times with other values. */
export const groupWords = ({ jobs: parts, ratio, balanced }: Lane): string => {
  if (ratio === undefined)
    return `This job runs ${parts.length} times, each time with other settings (a matrix). The time is that of the slowest one.`
  const uneven = balanced
    ? ''
    : ` It ran ${longerThan((ratio - 1) * 100, 'the average one')}: see ${runTabLabel.shards}.`
  return `Split into ${parts.length} parts. The time is that of the slowest one.${uneven}`
}

type GroupHeadProps = Cols &
  ReturnType<typeof groupLook> & {
    group: string
    label: string
    words: string
    count: number
    idle: boolean
    uneven: boolean
    open: boolean
    notes: number
  }

const GroupHead = memo(
  ({
    group,
    label,
    words,
    count,
    idle,
    status,
    conclusion,
    uneven,
    open,
    notes,
    ...cols
  }: GroupHeadProps) => (
    <Tooltip title={label} description={words}>
      {(bind) => (
        <button
          type="button"
          {...bind}
          className={`job-row is-group${idle ? ' is-idle' : ''}`}
          aria-expanded={open}
          onClick={() => flipInAddress(group, open)}
        >
          <span className="job-name">
            <Caret open={open} />
            <StatusIcon status={status} conclusion={conclusion} size={14} />
            <span className="job-label">{label}</span>
            <span className="count-pill mono">{count}</span>
            {uneven ? (
              <span className="job-flag">
                <Badge tone="warn">Uneven split</Badge>
              </span>
            ) : null}
            <NoteCount n={notes} />
          </span>
          <Cells {...cols} />
        </button>
      )}
    </Tooltip>
  ),
)
GroupHead.displayName = 'GroupHead'

/** The jobs of an attempt with how long each waited and ran, those of a matrix in one row that opens; after them the ones that were not run again, by the attempt that ran them. */
export const JobsList = ({ id, view, attempts, drift, selected, onSelect }: JobsListProps) => {
  const groups = groupsOf(usePlace())
  const { currentData: notes } = useRunAnnotationsQuery(
    { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt },
    { skip: view.run.provider !== 'github' },
  )
  const earlier = useMemo(() => earlierJobs(view, attempts), [view, attempts])
  const wall = wallOf(view, drift)
  const all = view.jobs ?? []
  const press = (e: MouseEvent<HTMLElement>) => {
    const row = e.target instanceof Element ? e.target.closest<HTMLElement>('[data-job]') : null
    if (row) onSelect(Number(row.dataset['job']))
  }
  const row = (j: JobView, label: string, kept: boolean) => (
    <li key={j.id}>
      <JobRow
        job={j}
        label={label}
        idle={kept || !didRun(j)}
        selected={j.id === selected}
        notes={countOf(notes, j.id)}
        {...(kept ? colsOfKept([j]) : colsOf([j], wall, drift))}
      />
    </li>
  )
  const group = (lane: Lane, kept: boolean) => {
    const open = groupOpen(groups, lane, selected)
    return (
      <li key={lane.key} className="job-group">
        <GroupHead
          group={lane.key}
          label={lane.label}
          words={groupWords(lane)}
          count={lane.jobs.length}
          idle={kept}
          uneven={lane.ratio !== undefined && !lane.balanced}
          open={open}
          notes={lane.jobs.reduce((n, j) => n + countOf(notes, j.id), 0)}
          {...groupLook(lane.jobs)}
          {...(kept ? colsOfKept(lane.jobs) : colsOf(lane.jobs, wall, drift))}
        />
        {open ? (
          <ul className="job-members">{lane.jobs.map((j, at) => row(j, nameInLane(lane, at), kept))}</ul>
        ) : null}
      </li>
    )
  }
  const list = (rows: Lane[], kept: boolean) => (
    <ul className="jobs-list" onClick={press}>
      {rows.map((lane) =>
        lane.jobs.length > 1 ? group(lane, kept) : lane.jobs.map((j) => row(j, j.name, kept)),
      )}
    </ul>
  )
  return (
    <Cell
      id={id}
      title="Jobs"
      size="fill"
      {...(all.length > 0 ? { meta: jobsMeta(view, wall) } : {})}
      info="Every job of this workflow, with how long it waited for a machine, how long it ran and what share of the duration of the run that is. Pick a job to see its steps. A job that is split into parts, or that runs several times with other settings, is one row; open it to see each of them. The run ends when the jobs on the longest path end, so these are the ones to make faster. A job that was not run again stands at the end, with its result and the time it took in the attempt that ran it."
      menu={{
        data: all.map((j) => ({
          id: j.id,
          name: j.name,
          status: j.status,
          conclusion: j.conclusion ?? null,
          queue_s: j.queue_s,
          duration_s: asItRan(j).duration_s,
          critical: j.critical,
          ...(isKept(j) ? { not_run_again: true } : {}),
        })),
      }}
    >
      {all.length === 0 ? (
        view.run.status === 'completed' ? (
          <Empty title="No jobs reported">Open the workflow on GitHub to check its history.</Empty>
        ) : (
          <Empty title="Waiting for jobs">Jobs appear when the provider reports them.</Empty>
        )
      ) : (
        <div className="jobs">
          <div className="jobs-head">
            <span>Job</span>
            <span className="jc-q">
              <Tip tip="How long the job waited for a free machine before it started">Waited</Tip>
            </span>
            <span className="jc-t">Duration</span>
            <span className="jc-s">
              <Tip tip="How long the job ran as a share of the duration of the run. Jobs run side by side, so shares can add up to more than 100%.">
                % of run
              </Tip>
            </span>
          </div>
          {list(lanes(view), false)}
          {earlier.map(({ from, count, lanes: ran }) => (
            <section key={from} aria-label={`From ${fromEarlier(from)}`}>
              <h3 className="jobs-from">
                From {fromEarlier(from)}, not run again
                <span className="count-pill mono">{count}</span>
              </h3>
              {list(ran, true)}
            </section>
          ))}
        </div>
      )}
    </Cell>
  )
}
