import { memo } from 'react'
import { duration, plural } from '../../../lib/format'
import type { JobView } from '../../../model/types'
import { Icon, StatusIcon } from '../../../ui'
import type { RunCaches } from '../../performance/cacheUses'
import { groupLook, isWaiting, jobDuration } from '../derive'
import type { Placed } from './layout'
import { hasNotes, legColumns, notesOf, speaker, spentOf, stateOf, type Notes } from './node'
import type { Box, Leg } from './plan'
import { StripBar } from './StripBar'
import { stripOf } from './strip'

export type CanvasNodeProps = {
  box: Box
  at: Placed
  caches: RunCaches | undefined
  drift: number
  picked: number | null
  stop: number | null
  after: string
  dim: boolean
}

const LEG_FOLD = 0.015

const timeOf = (job: JobView, drift: number): string =>
  isWaiting(job)
    ? job.status === 'waiting'
      ? 'on hold'
      : 'waiting'
    : job.conclusion === 'skipped'
      ? 'skipped'
      : duration(jobDuration(job, drift))

const NoteLine = ({ notes }: { notes: Notes }) => (
  <span className="cv-notes">
    {notes.hit > 0 ? (
      <span className="is-hit">
        <Icon name="bolt" size={12} />
        {notes.hit} hit
      </span>
    ) : null}
    {notes.miss > 0 ? (
      <span className="is-miss">
        <Icon name="bolt" size={12} />
        {notes.miss} miss
      </span>
    ) : null}
    {notes.wait > 0 ? (
      <span className="is-wait">
        <Icon name="clock" size={12} />
        {duration(notes.wait)} waiting
      </span>
    ) : null}
  </span>
)

const LegRow = memo(
  ({
    leg,
    caches,
    drift,
    longest,
    picked,
    stop,
  }: {
    leg: Leg
    caches: RunCaches | undefined
    drift: number
    longest: number
    picked: boolean
    stop: boolean
  }) => {
    const { job, name } = leg
    const spent = jobDuration(job, drift)
    const strip = stripOf(job, caches, drift, Math.max(1, spent * LEG_FOLD))
    return (
      <li>
        <button
          type="button"
          className="cv-leg"
          data-job={job.id}
          aria-pressed={picked}
          tabIndex={stop ? 0 : -1}
        >
          <StatusIcon status={job.status} conclusion={job.conclusion} size={13} />
          <span className="cv-leg-name" data-full={job.name}>
            {name}
          </span>
          <StripBar strip={strip} share={longest > 0 ? strip.total / longest : 0} />
          <em className="mono">{timeOf(job, drift)}</em>
        </button>
      </li>
    )
  },
)

/** One node of the canvas: a job with its strip and notes, or a matrix with one row for each of its jobs. */
export const CanvasNode = memo(({ box, at, caches, drift, picked, stop, after, dim }: CanvasNodeProps) => {
  const look = groupLook(box.legs.map((l) => l.job))
  const [only] = box.legs
  const single = box.legs.length === 1 && only ? only.job : null
  const open = single ?? speaker(box)
  if (!open) return null
  const notes = single ? notesOf(single, caches, drift) : null
  const holds = box.legs.some((l) => l.job.id === picked)
  const columns = legColumns(box.legs.length)
  const longest = single
    ? 0
    : Math.max(...box.legs.map((l) => jobDuration(l.job, drift) + (l.job.progress?.eta_s ?? 0)))
  const head = (
    <span className="cv-head">
      <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
      <span className="cv-name" data-full={single?.name ?? box.name}>
        {box.name}
      </span>
      {single ? null : (
        <span className="cv-count">
          {box.legs.length}
          <span className="visually-hidden"> jobs</span>
        </span>
      )}
      <em className="mono">{single ? timeOf(single, drift) : duration(spentOf(box, drift))}</em>
    </span>
  )
  return (
    <li
      className={`cv-node is-${stateOf(box)}${holds ? ' has-pick' : ''}${dim ? ' is-dim' : ''}`}
      style={{ transform: `translate(${at.x}px, ${at.y}px)`, inlineSize: at.width, blockSize: at.height }}
      data-box={box.id}
    >
      <button
        type="button"
        className="cv-job"
        data-job={open.id}
        data-head
        aria-pressed={single ? single.id === picked : undefined}
        tabIndex={single && single.id === stop ? 0 : -1}
      >
        {head}
        {single ? <StripBar strip={stripOf(single, caches, drift)} /> : null}
        {notes && single && hasNotes(single, notes) ? <NoteLine notes={notes} /> : null}
        <span className="visually-hidden">{after}</span>
      </button>
      {single ? null : (
        <ul
          className="cv-legs"
          aria-label={`${box.name}, ${plural(box.legs.length, 'job')}`}
          style={{ gridTemplateRows: `repeat(${Math.ceil(box.legs.length / columns)}, auto)` }}
        >
          {box.legs.map((l) => (
            <LegRow
              key={l.job.id}
              leg={l}
              caches={caches}
              drift={l.job.status === 'in_progress' ? drift : 0}
              longest={longest}
              picked={l.job.id === picked}
              stop={l.job.id === stop}
            />
          ))}
        </ul>
      )}
    </li>
  )
})
