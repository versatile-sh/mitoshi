import { useSyncExternalStore } from 'react'
import { editPlace, linkTo, onPlace, place, queryOf, replacePlace } from '../app/address'

const NAMED = 'panel'
const LARGE = 'viewPanel'

const withPanel = (param: string, id: string): string => editPlace(place(), (q) => q.set(param, id))

/** The panel the address leads to, which opens where it stands. */
export const panelParam = (): string | null => queryOf(place()).get(NAMED)

/** The link that leads to a panel of this page. */
export const shareLink = (id: string): string => linkTo(withPanel(NAMED, id))

/** Whether this panel has the whole page for itself. */
export const useLarge = (id: string | undefined): boolean =>
  useSyncExternalStore(
    onPlace,
    () => id !== undefined && queryOf(place()).get(LARGE) === id,
    () => false,
  )

/** The panel that has the whole page, or null. */
export const useLargeId = (): string | null =>
  useSyncExternalStore(
    onPlace,
    () => queryOf(place()).get(LARGE),
    () => null,
  )

/** Gives a panel the whole page, without an entry of the history. */
export const openLarge = (id: string): void => replacePlace(withPanel(LARGE, id))

/** Puts the panel that has the whole page back in its place. */
export const closeLarge = (): void => replacePlace(editPlace(place(), (q) => q.delete(LARGE)))

/** The link that opens the page with this panel on all of it. */
export const largeLink = (id: string): string => linkTo(withPanel(LARGE, id))
