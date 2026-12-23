import { memo, type MouseEvent } from 'react'
import { usePlace } from '../../app/route'
import { useRunAnnotationsQuery, notesOf, type RunAnnotations } from './runExtrasApi'
import { duration, plural, ratio } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { Badge, Cell, Empty, Icon, ShareBar, StatusIcon, Tip, Tooltip, capped, statusLook } from '../../ui'
import { inRun } from '../context/target'
import { Caret } from './Caret'
import { shardLabel } from './jobFacts'
import './parts.css'
import {
  didRun,
  groupLook,
  isFailed,
  isWaiting,
  jobDuration,
  lanes,
  queueOf,
  shareOfRun,
  wallOf,
  type Lane,
} from './derive'
import { flipInAddress, groupOpen, groupsOf } from './groups'

/** Job list scope and selection; `preview` shows only the first `rows`, failed jobs before the others, and links to the whole list. */
export type JobsListProps = {
  id: string
  view: RunView
  drift: number
  selected: number | null
  onSelect: (id: number) => void
  preview?: { rows: number; to: string }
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

const failedFirst = (all: Lane[]): Lane[] =>
  all.toSorted((a, b) => Number(b.jobs.some(isFailed)) - Number(a.jobs.some(isFailed)))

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

/** How many jobs there are, how many of them ended and failed, and how long the run took. */
export const jobsMeta = (view: RunView, wall: number): string => {
  const all = view.jobs ?? []
  const done = all.filter((j) => j.status === 'completed').length
  const failed = all.filter(isFailed).length
  const over = view.run.status === 'completed'
  return [
    done === all.length ? plural(all.length, 'job') : `${done} of ${plural(all.length, 'job')} done`,
    failed > 0 ? `${failed} failed` : '',
    wall > 0 ? `${over ? 'took' : 'running for'} ${duration(wall)}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

type JobRowProps = Cols & {
  job: JobView
  label: string
  selected: boolean
  notes: number
}

const JobRow = memo(({ job, label, selected, notes, ...cols }: JobRowProps) => (
  <Tooltip
    title={job.name}
    description={job.critical ? 'On the critical path: the run ends when these jobs end' : undefined}
    whenCut={label === job.name && !job.critical}
  >
    {(bind) => (
      <button
        type="button"
        {...bind}
        className={`job-row${selected ? ' is-selected' : ''}${didRun(job) ? '' : ' is-idle'}`}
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
              <span>critical path</span>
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

type GroupHeadProps = Cols &
  ReturnType<typeof groupLook> & {
    group: string
    label: string
    count: number
    unbalanced: number
    open: boolean
    notes: number
  }

const GroupHead = memo(
  ({ group, label, count, status, conclusion, unbalanced, open, notes, ...cols }: GroupHeadProps) => (
    <Tooltip
      title={label}
      description={
        unbalanced > 0
          ? `${count} shards, the time is the slowest. It takes ${ratio(unbalanced)} the average: see Shards.`
          : `${count} shards, the time is the slowest.`
      }
    >
      {(bind) => (
        <button
          type="button"
          {...bind}
          className="job-row is-group"
          aria-expanded={open}
          onClick={() => flipInAddress(group, open)}
        >
          <span className="job-name">
            <Caret open={open} />
            <StatusIcon status={status} conclusion={conclusion} size={14} />
            <span className="job-label">{label}</span>
            <span className="count-pill mono">{count}</span>
            {unbalanced > 0 ? (
              <span className="job-flag">
                <Badge tone="warn">Unbalanced {ratio(unbalanced)}</Badge>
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

/** Selectable job timing list with grouped matrix rows and outcome coverage. */
export const JobsList = ({ id, view, drift, selected, onSelect, preview }: JobsListProps) => {
  const groups = groupsOf(usePlace())
  const { currentData: notes } = useRunAnnotationsQuery(
    { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt },
    { skip: preview !== undefined || view.run.provider !== 'github' },
  )
  const wall = wallOf(view, drift)
  const every = lanes(view)
  const limit = preview?.rows ?? Infinity
  const { rows: entries, hidden } = capped(every.length > limit ? failedFirst(every) : every, limit)
  const all = view.jobs ?? []
  const press = (e: MouseEvent<HTMLElement>) => {
    const row = e.target instanceof Element ? e.target.closest<HTMLElement>('[data-job]') : null
    if (row) onSelect(Number(row.dataset['job']))
  }
  const row = (j: JobView, label: string) => (
    <li key={j.id}>
      <JobRow
        job={j}
        label={label}
        selected={j.id === selected}
        notes={countOf(notes, j.id)}
        {...colsOf([j], wall, drift)}
      />
    </li>
  )
  const group = (lane: Lane) => {
    const open = groupOpen(groups, lane, selected)
    return (
      <li key={lane.key} className="job-group">
        <GroupHead
          group={lane.key}
          label={lane.label}
          count={lane.jobs.length}
          unbalanced={lane.balanced ? 0 : (lane.ratio ?? 0)}
          open={open}
          notes={lane.jobs.reduce((n, j) => n + countOf(notes, j.id), 0)}
          {...groupLook(lane.jobs)}
          {...colsOf(lane.jobs, wall, drift)}
        />
        {open ? <ul className="job-members">{lane.jobs.map((j) => row(j, shardLabel(j)))}</ul> : null}
      </li>
    )
  }
  return (
    <Cell
      id={id}
      title="Jobs"
      size={limit === Infinity ? 'fill' : 'grow'}
      {...(preview && hidden > 0 ? { seeAll: { to: preview.to, label: `All ${all.length}` } } : {})}
      {...(all.length > 0 ? { meta: jobsMeta(view, wall) } : {})}
      info="Every job of this workflow, with how long it waited for a runner, how long it ran and what share of the run's wall time that is. Pick a job to see its steps. Shards of one matrix are grouped; open a group to see each shard. The run ends when the jobs on the critical path end, so these are the ones to make faster."
      menu={{
        data: all.map((j) => ({
          id: j.id,
          name: j.name,
          status: j.status,
          conclusion: j.conclusion ?? null,
          queue_s: j.queue_s,
          duration_s: j.duration_s,
          critical: j.critical,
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
              <Tip tip="Time the job waited for a runner before it started">Queue</Tip>
            </span>
            <span className="jc-t">Duration</span>
            <span className="jc-s">
              <Tip tip="Job time as a share of the run's wall time. Jobs run in parallel, so shares can add up to more than 100%.">
                % of run
              </Tip>
            </span>
          </div>
          <ul className="jobs-list" onClick={press}>
            {entries.map((lane) =>
              lane.jobs.length > 1 ? group(lane) : lane.jobs.map((j) => row(j, j.name)),
            )}
          </ul>
        </div>
      )}
    </Cell>
  )
}
