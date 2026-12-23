import { neighbour, paneOf, rectsOf, type Node, type Side } from '../../lib/board'
import { pct } from '../../lib/format'
import { panelOf } from './catalog'

const beyond: Record<Side, string> = {
  left: 'left of',
  right: 'right of',
  top: 'above',
  bottom: 'below',
}

/** The name of a pane as the board shows it. */
export const nameOfPane = (root: Node, id: string): string => {
  const panel = paneOf(root, id)?.panel ?? ''
  return panelOf(panel)?.title ?? panel
}

/** Where a pane went, in words: past the panel it touched on that side, else to that edge of the board. */
export const saidOfStep = (before: Node, after: Node, id: string, side: Side): string => {
  const name = nameOfPane(before, id)
  if (before === after) return `${name} is at the ${side} already`
  const on = neighbour(before, id, side)
  return on === undefined
    ? `${name} moved to the ${side} edge of the board`
    : `${name} moved ${beyond[side]} ${nameOfPane(before, on)}`
}

/** How much of the board a pane has, in words. */
export const saidOfSize = (root: Node, id: string): string => {
  const r = rectsOf(root).get(id)
  return r
    ? `${nameOfPane(root, id)} has ${pct(r.w * 100)} of the width and ${pct(r.h * 100)} of the height`
    : ''
}
