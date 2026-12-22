import type { CSSProperties } from 'react'
import type { Piece } from './strip'
import './strip.css'

const grow = (seconds: number): CSSProperties => ({ flexGrow: Math.max(1, Math.round(seconds * 100)) })

/** The time of one job as pieces, each as wide as its share and coloured by what it was spent on. */
export const StripBar = ({
  pieces,
  left,
  width,
}: {
  pieces: readonly Piece[]
  left: number
  width?: string
}) => (
  <span className="strip" style={width ? { inlineSize: width } : undefined} aria-hidden>
    {pieces.map((p) => (
      <i key={p.key} className={`strip-piece is-${p.tone}`} data-piece={p.key} style={grow(p.seconds)} />
    ))}
    {left > 0 ? <i className="strip-piece is-left" style={grow(left)} /> : null}
  </span>
)
