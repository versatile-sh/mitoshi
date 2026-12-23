import { memo } from 'react'
import { duration, plural } from '../../../lib/format'
import type { JobView, RunView } from '../../../model/types'
import { stepLabel } from '../../../model/read'
import { StatusIcon, statusLook } from '../../../ui'
import { Caret } from '../Caret'
import { readout, type JobRow } from '../chart'
import { groupLook, jobDuration } from '../derive'
import { Moving } from '../Moving'
import type { Entry, GroupEntry, JobEntry, StepEntry } from '../timeline'
import { CacheNotes } from './CacheNotes'
import { contextOfRow } from './context'
import { failedStep, type CacheCount } from './strip'

const ranOf = (row: JobRow, drift: number): number => (row.kind === 'ran' ? jobDuration(row.job, drift) : 0)

const runs = (row: JobRow): boolean => row.job.status === 'in_progress'

const timeText = ({ job, kind }: JobRow, drift: number): string => {
  switch (kind) {
    case 'ran':
      return duration(jobDuration(job, drift))
    case 'waiting':
      return job.status === 'waiting' ? 'on hold' : 'waiting'
    case 'skipped':
      return 'skipped'
    default:
      return 'not run'
  }
}

const groupTime = ({ rows }: GroupEntry, drift: number): string => {
  const [first] = rows
  return first && rows.every((r) => r.kind !== 'ran')
    ? timeText(first, 0)
    : duration(Math.max(0, ...rows.map((r) => ranOf(r, drift))))
}

const stepTime = ({ bar }: StepEntry, drift: number): string =>
  duration(bar.to - bar.from + (bar.status === 'in_progress' ? drift : 0))

/** The time a row shows; `drift` is how long ago the run was reported. */
export const timeOf = (entry: Entry, drift: number): string => {
  switch (entry.type) {
    case 'group':
      return groupTime(entry, drift)
    case 'job':
      return timeText(entry.row, drift)
    default:
      return stepTime(entry, drift)
  }
}

const isCounting = (entry: Entry): boolean => {
  switch (entry.type) {
    case 'group':
      return entry.rows.some(runs)
    case 'job':
      return runs(entry.row)
    default:
      return entry.bar.status === 'in_progress'
  }
}

const rowClass = (entry: Entry, ...more: string[]): string =>
  ['tl-name', isCounting(entry) ? 'has-clock' : '', ...more].filter(Boolean).join(' ')

const missedText = ({ miss }: CacheCount): string =>
  miss > 0 ? plural(miss, 'cache miss', 'cache misses') : ''

const groupText = (entry: GroupEntry, caches: CacheCount, drift: number): string => {
  const { status, conclusion } = groupLook(entry.lane.jobs)
  return [
    `${statusLook(status, conclusion).label}: ${plural(entry.rows.length, 'job')}`,
    entry.failed > 0 ? `${entry.failed} failed` : '',
    entry.rows.some((r) => r.kind === 'ran') ? `the longest took ${groupTime(entry, drift)}` : '',
    missedText(caches),
  ]
    .filter(Boolean)
    .join(', ')
}

const spentText = (row: JobRow, drift: number | null, wall: number): string => {
  if (row.kind === 'skipped') return ''
  return row.kind === 'cancelled' ? 'before it started' : readout(row, drift, wall)
}

const endText = (job: JobView, why: string): string => {
  const step = failedStep(job)
  return [statusLook(job.status, job.conclusion).label, step ? `in ${stepLabel(step.name).text}` : '', why]
    .filter(Boolean)
    .join(' ')
}

const jobText = (
  { job, row }: JobEntry,
  caches: CacheCount,
  drift: number | null,
  wall: number,
  why: string,
): string =>
  [
    [endText(job, why), spentText(row, drift, wall)].filter(Boolean).join(', '),
    row.critical ? 'on the longest path' : '',
    missedText(caches),
  ]
    .filter(Boolean)
    .join(' · ')

/** What a row is and how it went, in the words of its tooltip, with `why` a job did not do its work. Without `drift` a job that still runs says no time, for a row that counts it. */
export const wordsOf = (
  entry: Entry,
  caches: CacheCount,
  drift: number | null,
  wall: number,
  why = '',
): { title: string; text: string } => {
  switch (entry.type) {
    case 'group':
      return { title: entry.lane.label, text: groupText(entry, caches, drift ?? 0) }
    case 'job':
      return { title: entry.job.name, text: jobText(entry, caches, drift, wall, why) }
    default:
      return { title: stepLabel(entry.bar.name).full, text: stepTime(entry, drift ?? 0) }
  }
}

const Time = ({ entry, view }: { entry: Entry; view: RunView }) =>
  isCounting(entry) ? (
    <em className="mono is-counting">
      <Moving view={view}>{(d) => timeOf(entry, d)}</Moving>
    </em>
  ) : (
    <em className="mono">{timeOf(entry, 0)}</em>
  )

type NameProps<E extends Entry> = {
  entry: E
  /** Its place from the top. */
  at: number
  /** How many rows there are, when not all of them are in the list. */
  of?: number | undefined
  view: RunView
  caches: CacheCount
  picked: boolean
  wall: number
  /** Why its job did not do its work. */
  why?: string | undefined
  stop: boolean
}

const placeOf = ({ at, of }: Pick<NameProps<Entry>, 'at' | 'of'>) => ({
  style: { gridRow: at + 1 },
  'data-at': at,
  ...(of === undefined ? {} : { 'aria-posinset': at + 1, 'aria-setsize': of }),
})

const GroupName = ({ entry, view, caches, picked, wall, stop, ...place }: NameProps<GroupEntry>) => {
  const { lane, open, rows, failed } = entry
  const look = groupLook(lane.jobs)
  const { title, text } = wordsOf(entry, caches, null, wall)
  return (
    <li
      className={rowClass(entry, 'is-group', picked ? 'is-picked' : '')}
      data-row={entry.key}
      {...placeOf(place)}
    >
      <div className="tl-cell">
        <button
          type="button"
          className="tl-pick"
          data-tl-focus
          data-tl-key={entry.key}
          data-tl-open={open}
          data-group={entry.key}
          tabIndex={stop ? 0 : -1}
          aria-expanded={open}
          aria-label={`${title}. ${text}`}
        >
          <span className="tl-lead">
            <span className="tl-fold">
              <Caret open={open} />
            </span>
            <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
          </span>
          <span className="tl-what">
            <span className="tl-text" data-full={title} data-note={text}>
              {title}
            </span>
            <span className="tl-count">{rows.length}</span>
            <span className="tl-notes">
              {failed > 0 && !open ? <span className="strip-note is-fail">{failed} failed</span> : null}
              <CacheNotes
                run={view.run}
                caches={caches}
                nameOf={(id) => lane.jobs.find((j) => j.id === id)?.name ?? lane.label}
              />
            </span>
          </span>
          <Time entry={entry} view={view} />
        </button>
      </div>
    </li>
  )
}

const JobName = ({ entry, view, caches, picked, wall, why, stop, ...place }: NameProps<JobEntry>) => {
  const { job, name, expandable, expanded } = entry
  return (
    <li
      className={rowClass(entry, entry.nested ? 'is-nested' : '', picked ? 'is-picked' : '')}
      data-row={entry.key}
      data-context={contextOfRow(entry, view.run)}
      {...placeOf(place)}
    >
      <div className="tl-cell">
        {expandable ? (
          <button
            type="button"
            className="tl-fold"
            data-fold={job.id}
            tabIndex={-1}
            aria-expanded={expanded}
            aria-label={`Steps of ${job.name}`}
          >
            <Caret open={expanded} />
          </button>
        ) : (
          <span className="tl-fold" aria-hidden />
        )}
        <button
          type="button"
          className="tl-pick"
          data-tl-focus
          data-tl-key={entry.key}
          data-tl-open={expandable ? expanded : undefined}
          data-pick={job.id}
          tabIndex={stop ? 0 : -1}
          aria-pressed={picked}
          aria-controls={picked ? 'job-detail' : undefined}
          aria-label={`${job.name}. ${wordsOf(entry, caches, 0, wall, why).text}`}
        >
          <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
          <span className="tl-what">
            <span
              className="tl-text"
              data-full={job.name}
              data-note={wordsOf(entry, caches, null, wall, why).text}
            >
              {name}
            </span>
            <span className="tl-notes">
              <CacheNotes run={view.run} caches={caches} nameOf={() => job.name} />
            </span>
          </span>
          <Time entry={entry} view={view} />
        </button>
      </div>
    </li>
  )
}

const StepName = ({
  entry,
  view,
  stop,
  ...place
}: Pick<NameProps<StepEntry>, 'entry' | 'view' | 'stop' | 'at' | 'of'>) => {
  const { job, bar } = entry
  const label = stepLabel(bar.name)
  return (
    <li
      className={rowClass(entry, 'is-step', entry.nested ? 'is-nested' : '')}
      data-row={entry.key}
      data-context={contextOfRow(entry, view.run)}
      {...placeOf(place)}
    >
      <div className="tl-cell">
        <button
          type="button"
          className="tl-pick"
          data-tl-focus
          data-tl-key={entry.key}
          data-pick={job.id}
          data-step={bar.number}
          tabIndex={stop ? 0 : -1}
          aria-label={`Step ${bar.number}, ${label.full}: ${timeOf(entry, 0)}. Open its log`}
        >
          <span
            className="tl-text"
            data-full={label.full}
            data-note={isCounting(entry) ? 'Running' : timeOf(entry, 0)}
          >
            {label.text}
          </span>
          <Time entry={entry} view={view} />
        </button>
      </div>
    </li>
  )
}

export type TimeNameProps = NameProps<Entry>

const sameEntry = (a: Entry, b: Entry): boolean => {
  if (a.type === 'group')
    return (
      b.type === 'group' &&
      a.open === b.open &&
      a.lane.label === b.lane.label &&
      a.rows.length === b.rows.length &&
      a.rows.every((r, i) => r.job === b.rows[i]?.job)
    )
  if (a.type === 'job')
    return (
      b.type === 'job' &&
      a.job === b.job &&
      a.name === b.name &&
      a.nested === b.nested &&
      a.expandable === b.expandable &&
      a.expanded === b.expanded
    )
  return b.type === 'step' && a.job === b.job && a.bar.number === b.bar.number && a.nested === b.nested
}

const sameStep = (a: CacheCount['first'], b: CacheCount['first']): boolean =>
  a?.job === b?.job && a?.step === b?.step

const sameCaches = (a: CacheCount, b: CacheCount): boolean =>
  a.miss === b.miss && a.hit === b.hit && sameStep(a.first, b.first) && sameStep(a.firstHit, b.firstHit)

/** Whether a row would be drawn the same: a new report of the run draws only the rows of the jobs that it changed. */
export const isSameName = (a: TimeNameProps, b: TimeNameProps): boolean =>
  a.at === b.at &&
  a.of === b.of &&
  a.picked === b.picked &&
  a.stop === b.stop &&
  a.wall === b.wall &&
  a.why === b.why &&
  sameEntry(a.entry, b.entry) &&
  sameCaches(a.caches, b.caches) &&
  (a.view === b.view || !isCounting(a.entry))

/** The left cell of one row of the timeline: what ran, how it ended and how long it took. */
export const TimeName = memo(
  ({ entry, ...rest }: TimeNameProps) =>
    entry.type === 'group' ? (
      <GroupName entry={entry} {...rest} />
    ) : entry.type === 'job' ? (
      <JobName entry={entry} {...rest} />
    ) : (
      <StepName entry={entry} view={rest.view} stop={rest.stop} at={rest.at} of={rest.of} />
    ),
  isSameName,
)
