import { createContext, useContext } from 'react'
import type { PanelAction } from './PanelMenu'

/** The place of a panel on a board: its id and its title there, the repository it is held to, which panel is meant when several are drawn together, what to say about a filter that it does not follow, and the actions its menu starts with. In a `bare` place a panel is a picture of itself, without its head and what can be done there. */
export type PanelPlace = {
  id: string
  only?: string | undefined
  title?: string | undefined
  about?: string | undefined
  leavesOut?: string | undefined
  bare?: true
  actions: readonly PanelAction[]
}

const Place = createContext<PanelPlace | null>(null)

/** Puts the panels inside it on a board, where each fills the room it gets. */
export const PanelPlaceProvider = Place.Provider

/** The place of a panel on a board, or null on a page. */
export const usePanelPlace = (): PanelPlace | null => useContext(Place)

/** Whether a panel is left out because its place is for another one of the same group. */
export const isLeftOut = (place: PanelPlace | null, id: string | undefined): boolean =>
  place?.only !== undefined && place.only !== id
