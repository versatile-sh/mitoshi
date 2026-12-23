import { memo, useLayoutEffect, type ReactNode } from 'react'
import { duration, plural } from '../../../lib/format'
import { stepLabel } from '../../../model/read'
import type { JobView, RunView } from '../../../model/types'
import { Icon, StatusIcon } from '../../../ui'
import { inRun } from '../../context/target'
import type { RunCaches } from '../../performance/cacheUses'
import { Caret } from '../Caret'
import { didRun, groupLook, isWaiting } from '../derive'
import { Moving } from '../Moving'
import type { Face } from './fold'
import type { Placed } from './layout'
import {
  columnWidth,
  FOOT,
  hasNotes,
  isExplained,
  isMoving,
  legNameWidth,
  longestOf,
  nodePieces,
  notesOf,
  paceOf,
  speaker,
  splitName,
  stateOf,
  stripRoom,
  timeOf,
  timeOfNode,
  type Broken,
  type Notes,
} from './node'
import { CacheNotes } from './CacheNotes'
import { StripBar } from './StripBar'
import { stripOf } from './strip'
import { EACH, useFilling } from './useFilling'

export type CanvasNodeProps = {
  box: Face
  at: Placed
  caches: RunCaches | undefined
  going: RunView | null
  picked: number | null
  stop: number | null
  after: string
  grown: () => void
  bare?: boolean
}

const nameIn = (box: Face, id: number): string => {
  const leg = box.legs.find((l) => l.job.id === id)
  return box.legs.length > 1 && leg ? `${box.name} ${leg.name}` : box.name
}

const BrokenNote = ({ box, broken }: { box: Face; broken: Broken }) => {
  const { text, full } = stepLabel(broken.name)
  return (
    <span
      className="strip-note strip-cache is-fail"
      data-job={broken.job}
      data-piece={broken.step}
      data-full={text.endsWith('…') ? full : text}
      data-note={`Failed in ${nameIn(box, broken.job)}. Open its log`}
      data-context={inRun(broken)}
    >
      <Icon name="x" size={12} />
      <span className="strip-line">{text}</span>
    </span>
  )
}

const WaitNote = ({ box, wait, brief }: { box: Face; wait: NonNullable<Notes['wait']>; brief: boolean }) => (
  <span
    className={brief ? 'strip-note is-wait' : 'strip-note is-wait is-long'}
    data-full={`${box.legs.some((l) => isWaiting(l.job)) ? 'Waiting' : 'Waited'} ${duration(wait.seconds)} ${wait.cause}`}
    data-note={box.legs.length > 1 ? 'The longest wait of these jobs' : ''}
  >
    <span className="strip-figure">
      <Icon name="clock" size={12} />
      {duration(wait.seconds)}
    </span>
    <span className="strip-word">
      waiting
      {brief ? null : <span className="strip-more"> {wait.cause}</span>}
    </span>
  </span>
)

const NoteLine = ({ box, notes }: { box: Face; notes: Notes }) => {
  const { why, broken, failed, miss, hit, wait } = notes
  const others = [why, broken, failed, miss, hit].filter(Boolean).length
  return (
    <span className={others + (wait ? 1 : 0) > 2 ? 'cv-notes is-full' : 'cv-notes'}>
      {why ? (
        <span className="strip-note strip-line" data-full={why}>
          {why}
        </span>
      ) : null}
      {broken ? <BrokenNote box={box} broken={broken} /> : null}
      {failed > 0 ? <span className="strip-note is-fail">{failed} failed</span> : null}
      <CacheNotes always caches={notes} nameOf={(id) => nameIn(box, id)} />
      {wait ? <WaitNote box={box} wait={wait} brief={others > 1 || Boolean(why || broken)} /> : null}
    </span>
  )
}

type JobStripProps = {
  box: Face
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
      {...(box.rows.length > 0 ? { width: `max(12px, ${share}%)` } : { room: stripRoom(box) })}
    />
  )
})

type OfNode = { box: Face; job: JobView; caches: RunCaches | undefined; going: RunView | null }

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

const LegName = ({ job, name }: { job: JobView; name: string }) => {
  const [start, end] = splitName(name)
  return (
    <span className="cv-leg-name" data-full={job.name}>
      {start ? <span className="cv-leg-start">{start}</span> : null}
      <span className="cv-leg-end">{end}</span>
    </span>
  )
}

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
      <LegName job={job} name={name} />
      {didRun(job) ? <Strips box={box} job={job} caches={caches} going={going} /> : <span />}
      <em className="mono">
        <Moving view={job.status === 'in_progress' ? going : null}>{(d) => timeOf(job, d)}</Moving>
      </em>
    </button>
  </li>
))

type LegsProps = Pick<CanvasNodeProps, 'box' | 'caches' | 'going' | 'picked' | 'stop' | 'grown'> & {
  columns: number
}

const Legs = ({ box, columns, caches, going, picked, stop, grown }: LegsProps) => {
  const many = box.rows.length > EACH
  const drawn = useFilling(box.rows.length)
  useLayoutEffect(
    function dressTheNewRows() {
      if (many) grown()
    },
    [many, grown, drawn],
  )
  return (
    <ul
      className="cv-legs"
      aria-label={`${box.name}, ${box.fold === 'shut' ? 'jobs that failed' : plural(box.rows.length, 'job')}`}
      style={{
        gridTemplate: `repeat(${Math.ceil(box.rows.length / columns)}, auto) / repeat(${columns}, minmax(0, 1fr))`,
        ['--leg-name' as string]: `${legNameWidth(box)}px`,
      }}
    >
      {box.rows.slice(0, drawn).map((l) => (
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
  )
}

const Fold = ({ box, lead, stop }: { box: Face; lead: JobView; stop: boolean }) => {
  const open = box.fold === 'open'
  return (
    <button
      type="button"
      className="cv-fold"
      data-fold={box.id}
      data-job={lead.id}
      data-full={open ? 'Fold these jobs' : `Show all ${box.legs.length} jobs`}
      aria-expanded={open}
      aria-label={`${box.legs.length} jobs of ${box.name}`}
      tabIndex={stop ? 0 : -1}
      data-context={inRun({ job: lead.id })}
      data-layout-ignore="the button of the job keeps this place in its head free"
    >
      {box.legs.length}
      <Caret open={open} />
    </button>
  )
}

/** One node of the canvas: a job with its strip and notes, or a matrix with one row for each of its jobs; a folded matrix shows those that failed, and looks like a single job when none did. `bare` leaves it empty. With `going`, the run it belongs to, its times count and its strips fill by themselves. */
export const CanvasNode = memo((props: CanvasNodeProps) => {
  const { box, at, caches, going, picked, stop, after, grown, bare } = props
  const look = groupLook(box.legs.map((l) => l.job))
  const lead = speaker(box)
  if (!lead) return null
  const alone = box.rows.length === 0
  const holds = box.legs.some((l) => l.job.id === picked)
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
    className: `cv-node is-${stateOf(box)}${holds ? ' has-pick' : ''}${box.fold ? ` has-fold is-${box.fold}` : ''}`,
    style: { transform: `translate(${at.x}px, ${at.y}px)`, inlineSize: at.width, blockSize: at.height },
    'data-box': box.id,
  }
  if (bare) return <li {...place} />
  return (
    <li {...place}>
      <button
        type="button"
        className="cv-job"
        data-job={lead.id}
        aria-pressed={alone ? holds : undefined}
        tabIndex={alone && stop !== null ? 0 : -1}
        data-context={inRun({ job: lead.id })}
      >
        <span className="cv-head">
          <StatusIcon status={look.status} conclusion={look.conclusion} size={14} />
          <span className="cv-name" data-full={box.name}>
            {box.name}
          </span>
          {box.legs.length === 1 || box.fold ? null : (
            <span className="cv-count">
              {box.legs.length}
              <span className="visually-hidden"> jobs</span>
            </span>
          )}
          <em className="mono">
            <Moving view={isMoving(box) ? going : null}>{(d) => timeOfNode(box, d)}</Moving>
          </em>
        </span>
        {alone && didRun(lead) ? <Strips box={box} job={lead} caches={caches} going={going} /> : null}
        {isExplained(box) ? (
          <span className="cv-why strip-line" data-full={box.why}>
            {box.why}
          </span>
        ) : null}
        {alone ? notesAt((line) => line) : null}
        <span className="visually-hidden">{after}</span>
      </button>
      {box.fold ? <Fold box={box} lead={lead} stop={stop !== null} /> : null}
      {alone ? null : (
        <Legs
          key={box.fold}
          box={box}
          columns={Math.round(at.width / columnWidth(box))}
          caches={caches}
          going={going}
          picked={picked}
          stop={stop}
          grown={grown}
        />
      )}
      {alone
        ? null
        : notesAt((line) => (
            <div
              className="cv-foot"
              style={{ blockSize: FOOT }}
              data-job={lead.id}
              data-context={inRun({ job: lead.id })}
            >
              {line}
            </div>
          ))}
    </li>
  )
})
