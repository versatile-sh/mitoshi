import { useHash } from '../../app/route'
import { groupsOf, writeGroups } from '../canvas/focus'
import { duration } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { Cell, ShareBar, StatusIcon, Tip, Icon } from '../../ui'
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

export type JobsListProps = {
  id: string
  view: RunView
  drift: number
  selected: number | null
  onSelect: (id: number) => void
  fill?: boolean
}

type Cols = { queue: number; time: string; timeTip?: string; share: number; skipped: boolean }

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

const Cells = ({ cols, tip }: { cols: Cols; tip?: string }) => (
  <>
    <span className="jc-q mono">{cols.queue > 0 ? duration(cols.queue) : '–'}</span>
    <span className={`jc-t mono${cols.skipped ? ' is-muted' : ''}`} title={tip}>
      {cols.time}
    </span>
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
  <button
    type="button"
    className={`job-row${selected ? ' is-selected' : ''}${didRun(job) ? '' : ' is-idle'}`}
    aria-pressed={selected}
    onClick={() => onSelect(job.id)}
  >
    <span className="job-name">
      <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
      <span className="job-label">{label}</span>
      {job.critical ? <span className="crit" title="On the critical path" /> : null}
    </span>
    <Cells cols={colsOf([job], wall, drift)} />
  </button>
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
  return (
    <li className="job-group">
      <button type="button" className="job-row is-group" aria-expanded={open} onClick={onToggle}>
        <span className="job-name">
          <Icon name="chevron" size={14} className={`job-chevron${open ? '' : ' is-closed'}`} />
          <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
          <span className="job-label">{lane.label}</span>
          <span className="job-count mono">{lane.jobs.length}</span>
          {lane.ratio !== undefined && !lane.balanced ? (
            <Tip tip="Unbalanced: the slowest shard takes more than 1.25 times the average. See the Shards tab.">
              <span className="job-flag mono">{lane.ratio.toFixed(2)}×</span>
            </Tip>
          ) : null}
        </span>
        <Cells cols={colsOf(lane.jobs, wall, drift)} tip={`Slowest of ${lane.jobs.length} shards`} />
      </button>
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

export const JobsList = ({ id, view, drift, selected, onSelect, fill }: JobsListProps) => {
  const groups = groupsOf(useHash())
  const wall = wallOf(view, drift)
  const entries = lanes(view)
  const all = view.jobs ?? []
  const open = (lane: Lane): boolean =>
    groups.shut.includes(lane.key)
      ? false
      : groups.open.includes(lane.key) || lane.jobs.some((j) => j.id === selected) || lane.jobs.some(isFailed)
  const toggle = (lane: Lane): void => {
    const rest = {
      open: groups.open.filter((k) => k !== lane.key),
      shut: groups.shut.filter((k) => k !== lane.key),
    }
    writeGroups(
      open(lane) ? { ...rest, shut: [...rest.shut, lane.key] } : { ...rest, open: [...rest.open, lane.key] },
    )
  }
  const critical = all.some((j) => j.critical)
  return (
    <Cell
      id={id}
      title="Jobs"
      span="full"
      scroll={fill ?? false}
      meta={`${view.run.workflow} · ${all.length} ${all.length === 1 ? 'job' : 'jobs'}`}
      info="Every job of this workflow, with how long it waited for a runner, how long it ran and what share of the run's wall time that is. Pick a job to see its steps. Shards of one matrix are grouped; open a group to see each shard."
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
      <div className="jobs">
        <div className="jobs-head">
          <span>Job</span>
          <span className="jc-q">
            <Tip tip="Time the job waited for a runner before it started">Queue</Tip>
          </span>
          <span className="jc-t">Time</span>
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
        {critical ? (
          <p className="jobs-key">
            <span className="crit" /> on the critical path: these jobs set when the run ends
          </p>
        ) : null}
      </div>
    </Cell>
  )
}
