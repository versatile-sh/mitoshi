import { useState } from 'react'
import type { Node } from '../../lib/board'
import { evenedAt, type Seam } from '../../lib/boardLayout'
import { linesUnder, pullLines } from './pull'
import type { Stage } from './stage'

type BoardLineProps = { seam: Seam; stage: Stage; root: Node; onDone: (root: Node) => void }

/** The line between two panels: pulled it shares their room anew, and a double click gives both the same, or figures what they need. Where lines meet the pointer takes all of them. */
export const BoardLine = ({ seam, stage, root, onDone }: BoardLineProps) => {
  const [keep] = useState(() => stage.keep(seam.id))
  return (
    <div
      ref={keep}
      className="board-line"
      data-dir={seam.dir}
      aria-hidden="true"
      onPointerMove={(e) => {
        if (e.buttons === 0)
          e.currentTarget.toggleAttribute('data-crossing', linesUnder(stage, seam.id, e).length > 1)
      }}
      onPointerDown={(e) => {
        if (e.button === 0) pullLines(e, seam.id, { stage, root, onDone })
      }}
      onDoubleClick={(e) => onDone(linesUnder(stage, seam.id, e).reduce(evenedAt, root))}
    />
  )
}
