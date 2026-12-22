import { memo } from 'react'
import { duration, plural } from '../../../lib/format'
import type { JobView } from '../../../model/types'
import { Icon, StatusIcon } from '../../../ui'
import type { RunCaches } from '../../performance/cacheUses'
import { didRun, groupLook, isWaiting, jobDuration } from '../derive'
import type { Placed } from './layout'
import {
  FOOT,
  hasNotes,
  legNameWidth,
  longestOf,
  NODE_WIDTH,
  nodePieces,
  notesOf,
  speaker,
  spentOf,
  stateOf,
  type Notes,
} from './node'
import { MissNote } from './MissNote'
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

const timeOf = (job: JobView, drift: number): string =>
  isWaiting(job)
    ? job.status === 'waiting'
      ? 'on hold'
      : 'waiting'
    : job.conclusion === 'skipped'
      ? 'skipped'
      : duration(jobDuration(job, drift))

const NoteLine = ({ box, notes }: { box: Box; notes: Notes }) => (
  <span className={notes.hit > 0 && notes.miss > 0 && notes.wait > 0 ? 'cv-notes is-full' : 'cv-notes'}>
    {notes.hit > 0 ? (
      <span className="strip-note is-hit">
        <span className="strip-figure">
          <Icon name="bolt" size={12} />
          {notes.hit}
        </span>
        <span className="strip-word">hit</span>
      </span>
    ) : null}
    <MissNote
      caches={notes}
      nameOf={(id) => {
        const leg = box.legs.find((l) => l.job.id === id)
        return box.legs.length > 1 && leg ? `${box.name} ${leg.name}` : box.name
      }}
    />
    {notes.wait > 0 ? (
      <span
        className="strip-note is-wait"
        data-full={`Waited ${duration(notes.wait)} for a runner`}
        data-note={box.legs.length > 1 ? 'The longest wait of these jobs' : ''}
      >
        <span className="strip-figure">
          <Icon name="clock" size={12} />
          {duration(notes.wait)}
        </span>
        <span className="strip-word">waiting</span>
      </span>
    ) : null}
  </span>
)

type LegRowProps = {
  box: Box
  leg: Leg
  caches: RunCaches | undefined
  drift: number
  longest: number
  picked: boolean
  stop: boolean
}

const LegRow = memo(({ box, leg, caches, drift, longest, picked, stop }: LegRowProps) => {
  const { job, name } = leg
  const strip = stripOf(job, caches, drift)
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
        {didRun(job) ? (
          <StripBar
            pieces={nodePieces(box, job, caches, drift, longest)}
            left={strip.left}
            width={`max(12px, ${longest > 0 ? ((strip.total / longest) * 100).toFixed(2) : 0}%)`}
          />
        ) : (
          <span />
        )}
        <em className="mono">{timeOf(job, drift)}</em>
      </button>
    </li>
  )
})

/** One node of the canvas: a job with its strip and notes, or a matrix with one row for each of its jobs. */
export const CanvasNode = memo(({ box, at, caches, drift, picked, stop, after, dim }: CanvasNodeProps) => {
  const look = groupLook(box.legs.map((l) => l.job))
  const [only] = box.legs
  const single = box.legs.length === 1 && only ? only.job : null
  const open = single ?? speaker(box)
  if (!open) return null
  const notes = notesOf(box, caches, drift)
  const holds = box.legs.some((l) => l.job.id === picked)
  const columns = Math.round(at.width / NODE_WIDTH)
  const longest = longestOf(box, drift)
  const strip = single && didRun(single) ? stripOf(single, caches, drift) : null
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
        {strip && single ? (
          <StripBar pieces={nodePieces(box, single, caches, drift)} left={strip.left} />
        ) : null}
        {single && hasNotes(notes) ? <NoteLine box={box} notes={notes} /> : null}
        <span className="visually-hidden">{after}</span>
      </button>
      {single ? null : (
        <ul
          className="cv-legs"
          aria-label={`${box.name}, ${plural(box.legs.length, 'job')}`}
          style={{
            gridTemplateRows: `repeat(${Math.ceil(box.legs.length / columns)}, auto)`,
            ['--leg-name' as string]: `${legNameWidth(box)}px`,
          }}
        >
          {box.legs.map((l) => (
            <LegRow
              key={l.job.id}
              box={box}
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
      {!single && hasNotes(notes) ? (
        <div className="cv-foot" style={{ blockSize: FOOT }} data-job={open.id}>
          <NoteLine box={box} notes={notes} />
        </div>
      ) : null}
    </li>
  )
})
