import type { CSSProperties } from 'react'
import type { Strip } from './strip'
import './strip.css'

const grow = (seconds: number): CSSProperties => ({ flexGrow: Math.max(1, Math.round(seconds * 100)) })

/** The time of one job as pieces, each as wide as its share and coloured by what it was spent on. */
export const StripBar = ({ strip, share = 1 }: { strip: Strip; share?: number }) => (
  <span className="strip" style={{ inlineSize: `${Math.max(3, share * 100)}%` }} aria-hidden>
    {strip.pieces.map((p) => (
      <i key={p.key} className={`piece is-${p.tone}`} data-piece={p.key} style={grow(p.seconds)} />
    ))}
    {strip.left > 0 ? <i className="piece is-left" style={grow(strip.left)} /> : null}
  </span>
)
