import { memo, type CSSProperties } from 'react'
import { duration } from '../../../lib/format'
import type { JobRow } from '../chart'
import { foldedLines, type Entry, type GroupEntry, type Trace } from '../timeline'
import { JobLines } from './JobLines'
import type { LinePart } from './lines'
import { pieceText, type Piece, type Tone } from './strip'
import './strip.css'

/** Where something stands on the time axis, as the variables the styles of the timeline read. */
export const at = (from: number, to: number = from): CSSProperties => ({
  ['--a' as string]: from.toFixed(2),
  ['--w' as string]: Math.max(0, to - from).toFixed(2),
})

const LEAST_WAIT_PX = 3

const LEAST_PX: Partial<Record<Tone, number>> = { miss: 5, fail: 5 }

/** Whether a job waited long enough to be seen at so many pixels to a second. */
export const waitShows = (row: JobRow, px: number): boolean =>
  (row.kind === 'ran' || row.kind === 'waiting') && (row.queueTo - row.queueFrom) * px >= LEAST_WAIT_PX

const partsOf = (row: JobRow, pieces: readonly Piece[], waits: boolean, px: number): LinePart[] => {
  const part = (tone: LinePart['tone'], from: number, to: number, least = 1.5): LinePart => ({
    tone,
    x: from * px,
    width: Math.max(least, (to - from) * px - 1),
  })
  return [
    ...(waits && waitShows(row, px) ? [part('wait', row.queueFrom, row.queueTo)] : []),
    ...pieces.map((p) =>
      part(p.tone, row.runFrom + p.from, row.runFrom + p.from + p.seconds, LEAST_PX[p.tone]),
    ),
    ...(row.etaTo > row.runTo ? [part('left', row.runTo, row.etaTo)] : []),
  ]
}

const Bars = ({
  row,
  pieces,
  waits,
  px,
}: {
  row: JobRow
  pieces: readonly Piece[]
  waits: boolean
  px: number
}) => (
  <>
    {waits && waitShows(row, px) ? (
      <i
        className="tl-wait"
        style={at(row.queueFrom, row.queueTo)}
        data-full={`Waited ${duration(row.queueTo - row.queueFrom)} for a runner`}
        data-note={row.job.name}
      />
    ) : null}
    {pieces.map((p) => (
      <i
        key={p.key}
        className={`piece is-${p.tone}`}
        data-piece={p.key}
        style={at(row.runFrom + p.from, row.runFrom + p.from + p.seconds)}
      />
    ))}
    {row.etaTo > row.runTo ? <i className="piece is-left" style={at(row.runTo, row.etaTo)} /> : null}
  </>
)

const Path = ({ trace }: { trace: Trace | undefined }) =>
  trace ? (
    <>
      {trace.lines.map((l) => (
        <i key={l.from} className="tl-path" style={at(l.from, l.to)} />
      ))}
      {trace.turns.map((t) => (
        <i key={`${t.part} ${t.at}`} className={`tl-turn is-${t.part}`} style={at(t.at)} />
      ))}
    </>
  ) : null

/** The room a row takes besides a plain one: what the lines of a folded matrix need. */
export const roomOf = (entry: Entry, most: number): CSSProperties | undefined =>
  entry.type === 'group' && !entry.open
    ? { ['--tl-more' as string]: `${foldedLines(entry.rows.length, most).height}px` }
    : undefined

const laneClass = (entry: Entry): string => (entry.type === 'step' ? 'tl-lane is-step' : 'tl-lane')

/** A lane that is far from the screen: its room, and nothing in it. */
export const FarLane = ({ entry, most }: { entry: Entry; most: number }) => (
  <div className={laneClass(entry)} data-row={entry.key} style={roomOf(entry, most)} />
)

export type TimeLaneProps = {
  entry: Entry
  piecesOf: (job: number) => readonly Piece[]
  step: Piece | undefined
  trace: Trace | undefined
  waits: boolean
  px: number
  most: number
  picked: number | null
}

const Folded = ({
  entry,
  piecesOf,
  waits,
  px,
  most,
  picked,
}: Pick<TimeLaneProps, 'piecesOf' | 'waits' | 'px' | 'most' | 'picked'> & { entry: GroupEntry }) => {
  const { line, pitch } = foldedLines(entry.rows.length, most)
  return (
    <>
      <JobLines
        jobs={entry.rows.map((row) => partsOf(row, piecesOf(row.job.id), waits, px))}
        pitch={pitch}
        line={line}
        picked={entry.rows.findIndex((r) => r.job.id === picked)}
      />
      {entry.span ? (
        <i
          className="tl-hit"
          data-group={entry.key}
          data-full={entry.lane.label}
          data-note="Click to see each job"
          style={at(entry.span.from, entry.span.to)}
        />
      ) : null}
    </>
  )
}

/** The right half of one row of the timeline: when a job waited and ran, as pieces on the shared axis. */
export const TimeLane = memo(({ entry, piecesOf, step, trace, waits, px, most, picked }: TimeLaneProps) => {
  const words = step ? pieceText(step) : null
  return (
    <div
      className={laneClass(entry)}
      data-row={entry.key}
      data-job={entry.type === 'job' ? entry.job.id : undefined}
      style={roomOf(entry, most)}
    >
      {entry.type === 'job' ? (
        <Bars row={entry.row} pieces={piecesOf(entry.job.id)} waits={waits} px={px} />
      ) : entry.type === 'step' ? (
        step && words ? (
          <i
            className={`piece is-${step.tone}`}
            data-pick={entry.job.id}
            data-step={entry.bar.number}
            data-full={words.title}
            data-note={words.text}
            style={at(entry.bar.from, entry.bar.to)}
          />
        ) : null
      ) : !entry.open ? (
        <Folded entry={entry} piecesOf={piecesOf} waits={waits} px={px} most={most} picked={picked} />
      ) : entry.span ? (
        <i className="tl-span" data-group={entry.key} style={at(entry.span.from, entry.span.to)} />
      ) : null}
      <Path trace={trace} />
    </div>
  )
})
