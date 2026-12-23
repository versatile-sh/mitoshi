import { useSyncExternalStore } from 'react'
import { editPlace, linkTo, onPlace, place, queryOf, replacePlace } from '../app/address'

const NAMED = 'panel'
const LARGE = 'viewPanel'

const withPanel = (param: string, id: string): string => editPlace(place(), (q) => q.set(param, id))

/** The panel the address leads to, which opens where it stands. */
export const panelParam = (): string | null => queryOf(place()).get(NAMED)

/** The link that leads to a panel of this page. */
export const shareLink = (id: string): string => linkTo(withPanel(NAMED, id))

/** Whether the address opens this panel large, in a dialog. */
export const useLarge = (id: string): boolean =>
  useSyncExternalStore(
    onPlace,
    () => queryOf(place()).get(LARGE) === id,
    () => false,
  )

/** Opens a panel large, without an entry of the history. */
export const openLarge = (id: string): void => replacePlace(withPanel(LARGE, id))

/** Closes the panel that is open large. */
export const closeLarge = (): void => replacePlace(editPlace(place(), (q) => q.delete(LARGE)))

/** The link that opens a panel large. */
export const largeLink = (id: string): string => linkTo(withPanel(LARGE, id))
