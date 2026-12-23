import { useState } from 'react'
import type { Node } from '../../lib/board'
import { evenedAt, type Seam } from '../../lib/boardLayout'
import { pullLine } from './pull'
import type { Stage } from './stage'

type BoardLineProps = { seam: Seam; stage: Stage; root: Node; onDone: (root: Node) => void }

/** The line between two panels: pulled it shares their room anew, and a double click gives both the same. */
export const BoardLine = ({ seam, stage, root, onDone }: BoardLineProps) => {
  const [keep] = useState(() => stage.keep(seam.id))
  const here = () => stage.laid().lines.find((l) => l.id === seam.id)
  return (
    <div
      ref={keep}
      className="board-line"
      data-dir={seam.dir}
      aria-hidden="true"
      onPointerDown={(e) => {
        const line = here()
        if (line && e.button === 0) pullLine(e, { stage, root, line, onDone })
      }}
      onDoubleClick={() => {
        const line = here()
        if (line) onDone(evenedAt(root, line))
      }}
    />
  )
}
