import {
  asSeen,
  atEdge,
  edgeOf,
  freeId,
  heightened,
  isSplit,
  isWithin,
  moved,
  neighbour,
  panesOf,
  partWith,
  placed,
  rectsOf,
  scaled,
  swapped,
  type Dir,
  type Node,
  type Pane,
  type Side,
} from '../../lib/board'
import { pulled, type Laid, type Line } from '../../lib/boardLayout'
import { isFigure } from './known'

const NEAR = 0.001
const NOTCHES = 24

/** Whether a pane already stands along one whole edge of the board. */
const isAlong = (root: Node, id: string, side: Side): boolean => {
  const r = rectsOf(root).get(id)
  if (!r) return false
  const across = side === 'left' || side === 'right'
  const reach = across ? r.h : r.w
  const gap = { left: r.x, right: 1 - r.x - r.w, top: r.y, bottom: 1 - r.y - r.h }[side]
  return reach > 1 - NEAR && gap < NEAR
}

/** The board after a pane took one step to a side: past the pane it touches there, else along that edge of the board. */
export const steppedTo = (root: Node, id: string, side: Side): Node => {
  const on = neighbour(root, id, side)
  if (on !== undefined) return moved(root, id, { side, on })
  return isAlong(root, id, side) ? root : moved(root, id, { side, on: null })
}

/** The board after a pane became one notch larger or smaller in one direction, as the screen shows it now. */
export const notched = (root: Node, id: string, dir: Dir, larger: boolean, laid: Laid): Node => {
  const edge = edgeOf(root, id, dir)
  const line = edge && laid.lines.find((l) => l.id === `${edge.path.join('.')}/${edge.index}`)
  if (!edge || !line) return root
  const by = (line.length / NOTCHES) * (larger === edge.after ? 1 : -1)
  return pulled(root, line, line.at + by)
}

const givenHeight = ({ seen, figures }: Line, part: number, larger: boolean): readonly number[] => {
  if (figures.includes(part)) return larger ? [part] : []
  const isOnlyOther = seen.length === figures.length + 1
  return isOnlyOther && !larger ? figures : []
}

/** The board after a pane became `by` times as large in both directions, from the size it has on the screen. Figures have a height of their own from then on when they grow, or when they take what the only other panel gives up. */
export const resized = (root: Node, id: string, by: number, laid: Laid): Node => {
  const around = laid.lines
    .map((line) => ({ line, part: partWith(root, line.path, id) }))
    .filter(({ part }) => part >= 0)
  const seen = around.reduce((board, { line }) => asSeen(board, line.path, line.seen), root)
  return around.reduce(
    (board, { line, part }) =>
      heightened(board, line.path, new Map(givenHeight(line, part, by > 1).map((i) => [i, true]))),
    scaled(seen, id, by),
  )
}

/** The board after a pane took the place of the one before or after it, in the order of reading. */
export const reordered = (root: Node, id: string, later: boolean): Node => {
  const ids = panesOf(root).map((p) => p.id)
  const other = ids[ids.indexOf(id) + (later ? 1 : -1)]
  return other === undefined ? root : swapped(root, id, other)
}

/** The board with one more pane, where there is the most room for it; along an edge when the panes there are split too often already. */
export const added = (root: Node | null, pane: Omit<Pane, 'id'>): Node => {
  const one: Pane = { ...pane, id: freeId(root, pane.panel) }
  const best = placed(root, one, isFigure)
  if (root === null || isWithin(best) || !isSplit(root)) return best
  return atEdge(root, root.dir === 'row' ? 'right' : 'bottom', one, 1 / (root.parts.length + 1))
}
