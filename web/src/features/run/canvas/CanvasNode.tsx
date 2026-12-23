import { memo, type ReactNode } from 'react'
import { duration, plural } from '../../../lib/format'
import type { JobView, RunView } from '../../../model/types'
import { Icon, StatusIcon } from '../../../ui'
import { inRun } from '../../context/target'
import type { RunCaches } from '../../performance/cacheUses'
import { didRun, groupLook, isWaiting, jobDuration } from '../derive'
import { Moving } from '../Moving'
import type { Placed } from './layout'
import {
  FOOT,
  hasNotes,
  isMoving,
  legNameWidth,
  longestOf,
  NODE_WIDTH,
  nodePieces,
  notesOf,
  paceOf,
  speaker,
  spentOf,
  stateOf,
  type Notes,
} from './node'
import { CacheNotes } from './CacheNotes'
import type { Box } from './plan'
import { StripBar } from './StripBar'
import { stripOf } from './strip'

export type CanvasNodeProps = {
  box: Box
  at: Placed
  caches: RunCaches | undefined
  going: RunView | null
  picked: number | null
  stop: number | null
  after: string
  bare?: boolean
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
    <CacheNotes
      always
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

type JobStripProps = {
  box: Box
  job: JobView
  caches: RunCaches | undefined
  drift: number
  longest: number
}

const JobStrip = memo(({ box, job, caches, drift, longest }: JobStripProps) => {
  const { left, total } = stripOf(job, caches, drift)
  const share = longest > 0 ? Math.round((total / longest) * 1000) / 10 : 0
  return (
    <StripBar
      job={job.id}
      pieces={nodePieces(box, job, caches, drift, longest)}
      left={left}
      {...(box.legs.length > 1 ? { width: `max(12px, ${share}%)` } : {})}
    />
  )
})

type OfNode = { box: Box; job: JobView; caches: RunCaches | undefined; going: RunView | null }

const Strips = ({ box, job, caches, going }: OfNode) => (
  <Moving view={going} pace={paceOf(box)}>
    {(d) => (
      <JobStrip
        box={box}
        job={job}
        caches={caches}
        drift={job.status === 'in_progress' ? d : 0}
        longest={longestOf(box, d)}
      />
    )}
  </Moving>
)

type LegRowProps = OfNode & { name: string; picked: boolean; stop: boolean }

const LegRow = memo(({ box, job, name, caches, going, picked, stop }: LegRowProps) => (
  <li data-leg={job.id}>
    <button
      type="button"
      className="cv-leg"
      data-job={job.id}
      aria-pressed={picked}
      tabIndex={stop ? 0 : -1}
      data-context={inRun({ job: job.id })}
    >
      <StatusIcon status={job.status} conclusion={job.conclusion} size={13} />
      <span className="cv-leg-name" data-full={job.name}>
        {name}
      </span>
      {didRun(job) ? <Strips box={box} job={job} caches={caches} going={going} /> : <span />}
      <em className="mono">
        <Moving view={job.status === 'in_progress' ? going : null}>{(d) => timeOf(job, d)}</Moving>
      </em>
    </button>
  </li>
))

/** One node of the canvas: a job with its strip and notes, or a matrix with one row for each of its jobs; `bare` leaves it empty. With `going`, the run it belongs to, its times count and its strips fill by themselves. */
export const CanvasNode = memo(({ box, at, caches, going, picked, stop, after, bare }: CanvasNodeProps) => {
  const look = groupLook(box.legs.map((l) => l.job))
  const [only] = box.legs
  const single = box.legs.length === 1 && only ? only.job : null
  const open = single ?? speaker(box)
  if (!open) return null
  const holds = box.legs.some((l) => l.job.id === picked)
  const columns = Math.round(at.width / NODE_WIDTH)
  const waits = box.legs.some((l) => isWaiting(l.job))
  const notesAt = (wrap: (line: ReactNode) => ReactNode) => (
    <Moving view={waits ? going : null}>
      {(d) => {
        const notes = notesOf(box, caches, d)
        return hasNotes(notes) ? wrap(<NoteLine box={box} notes={notes} />) : null
      }}
    </Moving>
  )
  const place = {
    className: `cv-node is-${stateOf(box)}${holds ? ' has-pick' : ''}`,
    style: { transform: `translate(${at.x}px, ${at.y}px)`, inlineSize: at.width, blockSize: at.height },
    'data-box': box.id,
  }
  if (bare) return <li {...place} />
  return (
    <li {...place}>
      <button
        type="button"
        className="cv-job"
        data-job={open.id}
        data-head
        aria-pressed={single ? single.id === picked : undefined}
        tabIndex={single && single.id === stop ? 0 : -1}
        data-context={inRun({ job: open.id })}
      >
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
          <em className="mono">
            <Moving view={isMoving(box) ? going : null}>
              {(d) => (single ? timeOf(single, d) : duration(spentOf(box, d)))}
            </Moving>
          </em>
        </span>
        {single && didRun(single) ? <Strips box={box} job={single} caches={caches} going={going} /> : null}
        {single ? notesAt((line) => line) : null}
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
              job={l.job}
              name={l.name}
              caches={caches}
              going={going}
              picked={l.job.id === picked}
              stop={l.job.id === stop}
            />
          ))}
        </ul>
      )}
      {single
        ? null
        : notesAt((line) => (
            <div
              className="cv-foot"
              style={{ blockSize: FOOT }}
              data-job={open.id}
              data-context={inRun({ job: open.id })}
            >
              {line}
            </div>
          ))}
    </li>
  )
})
