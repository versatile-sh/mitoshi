import { useHash } from '../../app/route'
import { duration, plural, ratio } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { Badge, Cell, Empty, ShareBar, StatusIcon, Tip, Tooltip, statusLook } from '../../ui'
import { Caret } from './Caret'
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
import { flipGroup, groupOpen, groupsOf, writeGroups } from './groups'

/** Job list scope, selection and presentation. */
export type JobsListProps = {
  id: string
  view: RunView
  drift: number
  selected: number | null
  onSelect: (id: number) => void
  compact?: boolean
}

type Cols = { queue: number; time: string; share: number; skipped: boolean }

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
    share: slowest ? shareOfRun(slowest, wall, d) : 0,
    skipped: ran.length === 0,
  }
}

const Cells = ({ cols }: { cols: Cols }) => (
  <>
    <span className="jc-q mono">{cols.queue > 0 ? duration(cols.queue) : '–'}</span>
    <span className={`jc-t mono${cols.skipped ? ' is-muted' : ''}`}>{cols.time}</span>
    <span className="jc-s">
      <ShareBar value={cols.share} />
    </span>
  </>
)

const JobRow = ({
  job,
  label,
  wall,
  drift,
  selected,
  onSelect,
}: {
  job: JobView
  label: string
  wall: number
  drift: number
  selected: boolean
  onSelect: (id: number) => void
}) => (
  <Tooltip title={job.name} description={job.critical ? 'On the critical path' : undefined}>
    {(bind) => (
      <button
        type="button"
        {...bind}
        className={`job-row${selected ? ' is-selected' : ''}${didRun(job) ? '' : ' is-idle'}`}
        aria-pressed={selected}
        onClick={() => onSelect(job.id)}
      >
        <span className="job-name">
          <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
          <span className="job-label">{label}</span>
          <span className="job-outcome">{statusLook(job.status, job.conclusion).label}</span>
          {job.critical ? <span className="crit" role="img" aria-label="On the critical path" /> : null}
        </span>
        <Cells cols={colsOf([job], wall, drift)} />
      </button>
    )}
  </Tooltip>
)

const Group = ({
  lane,
  open,
  onToggle,
  wall,
  drift,
  selected,
  onSelect,
}: {
  lane: Lane
  open: boolean
  onToggle: () => void
  wall: number
  drift: number
  selected: number | null
  onSelect: (id: number) => void
}) => {
  const look = groupLook(lane.jobs)
  const unbalanced = lane.ratio !== undefined && !lane.balanced
  return (
    <li className="job-group">
      <Tooltip
        title={lane.label}
        description={
          unbalanced
            ? `${lane.jobs.length} shards, the time is the slowest. The slowest takes more than 1.25 times the average: see the Shards tab.`
            : `${lane.jobs.length} shards, the time is the slowest.`
        }
      >
        {(bind) => (
          <button
            type="button"
            {...bind}
            className="job-row is-group"
            aria-expanded={open}
            onClick={onToggle}
          >
            <span className="job-name">
              <Caret open={open} />
              <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
              <span className="job-label">{lane.label}</span>
              <span className="count-pill mono">{lane.jobs.length}</span>
              {unbalanced && lane.ratio !== undefined ? (
                <span className="job-flag mono">{ratio(lane.ratio)}</span>
              ) : null}
            </span>
            <Cells cols={colsOf(lane.jobs, wall, drift)} />
          </button>
        )}
      </Tooltip>
      {open ? (
        <ul className="job-members">
          {lane.jobs.map((j) => (
            <li key={j.id}>
              <JobRow
                job={j}
                label={`shard ${j.index ?? ''}`.trim()}
                wall={wall}
                drift={drift}
                selected={j.id === selected}
                onSelect={onSelect}
              />
            </li>
          ))}
        </ul>
      ) : null}
    </li>
  )
}

/** Selectable job timing list with grouped matrix rows and outcome coverage. */
export const JobsList = ({ id, view, drift, selected, onSelect, compact = false }: JobsListProps) => {
  const groups = groupsOf(useHash())
  const wall = wallOf(view, drift)
  const entries = lanes(view)
  const all = view.jobs ?? []
  const failed = all.filter(isFailed).length
  const completed = all.filter((j) => j.status === 'completed').length
  const open = (lane: Lane): boolean => groupOpen(groups, lane, selected)
  const toggle = (lane: Lane): void => writeGroups(flipGroup(groups, lane.key, open(lane)))
  return (
    <Cell
      id={id}
      title="Jobs"
      span="full"
      {...(compact ? ({ body: 'list', size: 's' } as const) : {})}
      meta={`${view.run.workflow} · ${plural(all.length, 'job')}`}
      info="Every job of this workflow, with how long it waited for a runner, how long it ran and what share of the run's wall time that is. Pick a job to see its steps. Shards of one matrix are grouped; open a group to see each shard. A dot marks a job on the critical path: these jobs set when the run ends."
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
          <Empty title="No jobs reported">Open the workflow on the provider to check its history.</Empty>
        ) : (
          <Empty title="Waiting for jobs">Jobs appear when the provider reports them.</Empty>
        )
      ) : (
        <>
          <div className="run-job-context">
            <span>
              {completed} of {all.length} jobs finished
            </span>
            {failed > 0 ? <Badge tone="danger">{failed} failed</Badge> : null}
            <span>{duration(wall)} wall time</span>
          </div>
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
            <ul className="jobs-list">
              {entries.map((lane) =>
                lane.jobs.length > 1 ? (
                  <Group
                    key={lane.key}
                    lane={lane}
                    open={open(lane)}
                    onToggle={() => toggle(lane)}
                    wall={wall}
                    drift={drift}
                    selected={selected}
                    onSelect={onSelect}
                  />
                ) : (
                  lane.jobs.map((j) => (
                    <li key={j.id}>
                      <JobRow
                        job={j}
                        label={j.name}
                        wall={wall}
                        drift={drift}
                        selected={j.id === selected}
                        onSelect={onSelect}
                      />
                    </li>
                  ))
                ),
              )}
            </ul>
          </div>
        </>
      )}
    </Cell>
  )
}
