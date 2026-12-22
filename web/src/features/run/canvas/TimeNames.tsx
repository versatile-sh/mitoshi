import { memo } from 'react'
import { duration, plural } from '../../../lib/format'
import { stepLabel } from '../../../model/read'
import { StatusIcon, statusLook } from '../../../ui'
import { Caret } from '../Caret'
import { readout, type JobRow } from '../chart'
import { groupLook, jobDuration } from '../derive'
import { foldedLines, type Entry, type GroupEntry, type JobEntry, type StepEntry } from '../timeline'
import { MissNote } from './MissNote'
import type { CacheCount } from './strip'

/** How long a job ran so far, or in a word why it has no time. */
export const timeText = ({ job, kind }: JobRow, drift: number): string => {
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

const keepInSight = (row: HTMLElement | null): void => row?.scrollIntoView({ block: 'nearest' })

const missedText = ({ miss }: CacheCount): string =>
  miss > 0 ? `, ${plural(miss, 'cache miss', 'cache misses')}` : ''

const GroupName = ({ entry, caches, stop }: { entry: GroupEntry; caches: CacheCount; stop: boolean }) => {
  const { lane, open, rows, slowest_s } = entry
  const [first] = rows
  const look = groupLook(lane.jobs)
  const ran = rows.some((r) => r.kind === 'ran')
  const time = ran || !first ? duration(slowest_s) : timeText(first, 0)
  const text = `${plural(rows.length, 'job')}${ran ? `, the longest took ${time}` : ''}${missedText(caches)}`
  return (
    <li
      className="tl-name is-group"
      data-row={entry.key}
      style={open ? undefined : { ['--tl-more' as string]: `${foldedLines(rows.length).height}px` }}
    >
      <button
        type="button"
        className="tl-pick"
        data-tl-focus
        data-tl-key={entry.key}
        data-tl-open={open}
        data-group={entry.key}
        tabIndex={stop ? 0 : -1}
        aria-expanded={open}
        aria-label={`${lane.label}: ${statusLook(look.status, look.conclusion).label}. ${text}`}
      >
        <span className="tl-lead">
          <span className="tl-fold">
            <Caret open={open} />
          </span>
          <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
        </span>
        <span className="tl-text" data-full={lane.label} data-note={text}>
          {lane.label}
        </span>
        <span className="tl-count">{rows.length}</span>
        <MissNote caches={caches} nameOf={(id) => lane.jobs.find((j) => j.id === id)?.name ?? lane.label} />
        <em className="mono">{time}</em>
      </button>
    </li>
  )
}

type JobNameProps = {
  entry: JobEntry
  caches: CacheCount
  picked: boolean
  drift: number
  wall: number
  stop: boolean
}

const JobName = ({ entry, caches, picked, drift, wall, stop }: JobNameProps) => {
  const { job, row, name, expandable, expanded } = entry
  const text = `${readout(row, drift, wall)}${row.critical ? ' · on the longest path' : ''}${missedText(caches)}`
  return (
    <li
      className={`tl-name${entry.nested ? ' is-nested' : ''}${picked ? ' is-picked' : ''}`}
      data-row={entry.key}
      ref={picked ? keepInSight : undefined}
    >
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
        aria-label={`${job.name}: ${statusLook(job.status, job.conclusion).label}. ${text}`}
      >
        <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
        <span className="tl-text" data-full={job.name} data-note={text}>
          {name}
        </span>
        <MissNote caches={caches} nameOf={() => job.name} />
        <em className="mono">{timeText(row, drift)}</em>
      </button>
    </li>
  )
}

const StepName = ({ entry, stop }: { entry: StepEntry; stop: boolean }) => {
  const { job, bar } = entry
  const label = stepLabel(bar.name)
  const time = duration(bar.to - bar.from)
  return (
    <li className={`tl-name is-step${entry.nested ? ' is-nested' : ''}`} data-row={entry.key}>
      <button
        type="button"
        className="tl-pick"
        data-tl-focus
        data-tl-key={entry.key}
        data-pick={job.id}
        data-step={bar.number}
        tabIndex={stop ? 0 : -1}
        aria-label={`Step ${bar.number}, ${label.full}: ${time}. Open its log`}
      >
        <span className="tl-text" data-full={label.full}>
          {label.text}
        </span>
        <em className="mono">{time}</em>
      </button>
    </li>
  )
}

export type TimeNameProps = {
  entry: Entry
  caches: CacheCount
  picked: boolean
  drift: number
  wall: number
  stop: boolean
}

/** The left cell of one row of the timeline: what ran, how it ended and how long it took. */
export const TimeName = memo(({ entry, caches, picked, drift, wall, stop }: TimeNameProps) =>
  entry.type === 'group' ? (
    <GroupName entry={entry} caches={caches} stop={stop} />
  ) : entry.type === 'job' ? (
    <JobName entry={entry} caches={caches} picked={picked} drift={drift} wall={wall} stop={stop} />
  ) : (
    <StepName entry={entry} stop={stop} />
  ),
)
