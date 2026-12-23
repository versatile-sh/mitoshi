import { memo } from 'react'
import { duration, plural } from '../../../lib/format'
import { stepLabel } from '../../../model/read'
import { StatusIcon, statusLook } from '../../../ui'
import { Caret } from '../Caret'
import { readout, type JobRow } from '../chart'
import { groupLook, jobDuration } from '../derive'
import { isSmall, type Entry, type GroupEntry, type JobEntry, type StepEntry } from '../timeline'
import { CacheNotes } from './CacheNotes'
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

const missedText = ({ miss }: CacheCount): string =>
  miss > 0 ? `, ${plural(miss, 'cache miss', 'cache misses')}` : ''

type GroupNameProps = { entry: GroupEntry; caches: CacheCount; picked: boolean; stop: boolean }

const GroupName = ({ entry, caches, picked, stop }: GroupNameProps) => {
  const { lane, open, rows, slowest_s, failed } = entry
  const [first] = rows
  const look = groupLook(lane.jobs)
  const ran = rows.some((r) => r.kind === 'ran')
  const time = ran || !first ? duration(slowest_s) : timeText(first, 0)
  const { label: state, tone } = statusLook(look.status, look.conclusion)
  const text = [
    `${state}: ${plural(rows.length, 'job')}`,
    failed > 0 ? `, ${failed} failed` : '',
    ran ? `, the longest took ${time}` : '',
    missedText(caches),
  ].join('')
  return (
    <li
      className={`tl-name is-group${isSmall(rows.length) || open ? '' : ' is-tall'}${picked ? ' is-picked' : ''}`}
      data-row={entry.key}
      data-tone={tone}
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
          aria-label={`${lane.label}. ${text}`}
        >
          <span className="tl-lead">
            <span className="tl-fold">
              <Caret open={open} />
            </span>
            <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
          </span>
          <span className="tl-what">
            <span className="tl-text" data-full={lane.label} data-note={text}>
              {lane.label}
            </span>
            <span className="tl-count">{rows.length}</span>
            <span className="tl-notes">
              {failed > 0 && !open ? <span className="strip-note is-fail">{failed} failed</span> : null}
              <CacheNotes
                caches={caches}
                nameOf={(id) => lane.jobs.find((j) => j.id === id)?.name ?? lane.label}
              />
            </span>
          </span>
          <em className="mono">{time}</em>
        </button>
      </div>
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
  const { label: state, tone } = statusLook(job.status, job.conclusion)
  const text = `${state}, ${readout(row, drift, wall)}${row.critical ? ' · on the longest path' : ''}${missedText(caches)}`
  return (
    <li
      className={`tl-name${entry.nested ? ' is-nested' : ''}${picked ? ' is-picked' : ''}`}
      data-row={entry.key}
      data-tone={tone}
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
          aria-label={`${job.name}. ${text}`}
        >
          <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
          <span className="tl-what">
            <span className="tl-text" data-full={job.name} data-note={text}>
              {name}
            </span>
            <span className="tl-notes">
              <CacheNotes caches={caches} nameOf={() => job.name} />
            </span>
          </span>
          <em className="mono">{timeText(row, drift)}</em>
        </button>
      </div>
    </li>
  )
}

const StepName = ({ entry, stop }: { entry: StepEntry; stop: boolean }) => {
  const { job, bar } = entry
  const label = stepLabel(bar.name)
  const time = duration(bar.to - bar.from)
  return (
    <li className={`tl-name is-step${entry.nested ? ' is-nested' : ''}`} data-row={entry.key}>
      <div className="tl-cell">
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
          <span className="tl-text" data-full={label.full} data-note={time}>
            {label.text}
          </span>
          <em className="mono">{time}</em>
        </button>
      </div>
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
    <GroupName entry={entry} caches={caches} picked={picked} stop={stop} />
  ) : entry.type === 'job' ? (
    <JobName entry={entry} caches={caches} picked={picked} drift={drift} wall={wall} stop={stop} />
  ) : (
    <StepName entry={entry} stop={stop} />
  ),
)
