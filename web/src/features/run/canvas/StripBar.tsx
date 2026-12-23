import type { CSSProperties } from 'react'
import { contextOfPiece } from './context'
import type { Piece } from './strip'
import { namesOn } from './words'
import './strip.css'

const grow = (seconds: number): CSSProperties => ({ flexGrow: Math.max(1, Math.round(seconds * 100)) })

type StripBarProps = {
  job: number
  pieces: readonly Piece[]
  left: number
  width?: string
  /** The pixels of the strip, where its pieces carry the names of their steps. */
  room?: number
}

/** The time of one job as pieces, each as wide as its share and coloured by what it was spent on. */
export const StripBar = ({ job, pieces, left, width, room = 0 }: StripBarProps) => {
  const names = room > 0 ? namesOn(pieces, left, room) : null
  return (
    <span className="strip" style={width ? { inlineSize: width } : undefined} aria-hidden>
      {pieces.map((p) => {
        const name = names?.get(p.key)
        return (
          <i
            key={p.key}
            className={`strip-piece is-${p.tone}`}
            data-piece={p.key}
            data-context={contextOfPiece(p, job)}
            style={grow(p.seconds)}
          >
            {name ? <b className="strip-name">{name}</b> : null}
          </i>
        )
      })}
      {left > 0 ? <i className="strip-piece is-left" style={grow(left)} /> : null}
    </span>
  )
}
