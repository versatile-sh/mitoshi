import { panesOf, type Node } from '../../lib/board'
import { closeLarge, openLarge, useLargeId } from '../../lib/panelLink'

/** The id of a pane in the page, under which its panel, its menu and the address know it. */
export const placeId = (pane: string): string => `pane-${pane}`

/** The pane that has the whole board, as the address says; null when each is in its place. */
export const useWhole = (root: Node): string | null => {
  const large = useLargeId()
  return large === null ? null : (panesOf(root).find((p) => placeId(p.id) === large)?.id ?? null)
}

/** Gives a pane the whole board, or with null every pane its place back. */
export const setWhole = (pane: string | null): void => {
  if (pane === null) closeLarge()
  else openLarge(placeId(pane))
}
