import { panesOf, type Node } from '../../lib/board'
import { isFigure } from './catalog'

/** How a board stands in one column: open figures two to a row, one that is left over alone, and how many rows there are. */
export type Column = { alone: ReadonlySet<string>; rows: number }

export const columnOf = (root: Node): Column => {
  const alone = new Set<string>()
  let rows = 0
  let waits: string | null = null
  const closeRow = (): void => {
    if (waits !== null) alone.add(waits)
    waits = null
  }
  for (const pane of panesOf(root)) {
    if (isFigure(pane) && !pane.folded) {
      if (waits === null) {
        rows += 1
        waits = pane.id
      } else waits = null
    } else {
      closeRow()
      rows += 1
    }
  }
  closeRow()
  return { alone, rows }
}
