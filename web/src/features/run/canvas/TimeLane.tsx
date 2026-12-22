import { memo, type CSSProperties } from 'react'
import { duration } from '../../../lib/format'
import type { JobRow } from '../chart'
import { foldedLines, type Entry, type Trace } from '../timeline'
import { pieceText, type Piece } from './strip'
import './strip.css'

/** Where something stands on the time axis, as the variables the styles of the timeline read. */
export const at = (from: number, to: number = from): CSSProperties => ({
  ['--a' as string]: from.toFixed(2),
  ['--w' as string]: Math.max(0, to - from).toFixed(2),
})

const NONE: readonly Piece[] = []

const LEAST_WAIT_PX = 3

/** Whether a job waited long enough to be seen at so many pixels to a second. */
export const waitShows = (row: JobRow, px: number): boolean =>
  (row.kind === 'ran' || row.kind === 'waiting') && (row.queueTo - row.queueFrom) * px >= LEAST_WAIT_PX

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

export type TimeLaneProps = {
  entry: Entry
  drawn: ReadonlyMap<number, readonly Piece[]>
  step: Piece | undefined
  trace: Trace | undefined
  waits: boolean
  px: number
}

/** The right half of one row of the timeline: when a job waited and ran, as pieces on the shared axis. */
export const TimeLane = memo(({ entry, drawn, step, trace, waits, px }: TimeLaneProps) => {
  if (entry.type === 'step') {
    const words = step ? pieceText(step) : null
    return (
      <div className="tl-lane is-step" data-row={entry.key}>
        {step && words ? (
          <i
            className={`piece is-${step.tone}`}
            data-pick={entry.job.id}
            data-step={entry.bar.number}
            data-full={words.title}
            data-note={words.text}
            style={at(entry.bar.from, entry.bar.to)}
          />
        ) : null}
        <Path trace={trace} />
      </div>
    )
  }
  if (entry.type === 'job')
    return (
      <div className="tl-lane" data-row={entry.key} data-job={entry.job.id}>
        <Bars row={entry.row} pieces={drawn.get(entry.job.id) ?? NONE} waits={waits} px={px} />
        <Path trace={trace} />
      </div>
    )
  if (entry.open)
    return (
      <div className="tl-lane is-open" data-row={entry.key}>
        {entry.span ? (
          <i className="tl-span" data-group={entry.key} style={at(entry.span.from, entry.span.to)} />
        ) : null}
        <Path trace={trace} />
      </div>
    )
  const { line, pitch, height } = foldedLines(entry.rows.length)
  return (
    <div
      className="tl-lane is-folded"
      data-row={entry.key}
      style={{ ['--tl-more' as string]: `${height}px`, ['--line-size' as string]: `${line}px` }}
    >
      <span className="tl-legs" style={{ gridAutoRows: `${pitch}px` }}>
        {entry.rows.map((row) => (
          <span key={row.job.id} className="tl-leg">
            <Bars row={row} pieces={drawn.get(row.job.id) ?? NONE} waits={waits} px={px} />
          </span>
        ))}
      </span>
      {entry.span ? (
        <i
          className="tl-hit"
          data-group={entry.key}
          data-full={entry.lane.label}
          data-note="Click to see each job"
          style={at(entry.span.from, entry.span.to)}
        />
      ) : null}
      <Path trace={trace} />
    </div>
  )
})
