import { useSyncExternalStore } from 'react'
import { place } from '../app/address'
import { onSearch, replaceSearch } from '../app/urlState'

const LARGE = 'viewPanel'

const queryOf = (hash: string): URLSearchParams => new URLSearchParams(hash.split('?')[1] ?? '')

const large = (): string | null => new URLSearchParams(location.search).get(LARGE)

/** The panel the address leads to, which opens where it stands. */
export const panelParam = (): string | null => queryOf(place()).get('panel')

/** The link that leads to a panel of this page. */
export const shareLink = (id: string): string => {
  const path = place().split('?')[0] ?? ''
  const q = queryOf(place())
  q.set('panel', id)
  return `${location.origin}${location.pathname}${location.search}${path}?${q.toString()}`
}

/** Whether this panel has the whole page for itself. */
export const useLarge = (id: string | undefined): boolean =>
  useSyncExternalStore(
    onSearch,
    () => id !== undefined && large() === id,
    () => false,
  )

/** The panel that has the whole page, or null. */
export const useLargeId = (): string | null => useSyncExternalStore(onSearch, large, () => null)

/** Gives a panel the whole page, without an entry of the history. */
export const openLarge = (id: string): void => replaceSearch((q) => q.set(LARGE, id))

/** Puts the panel that has the whole page back in its place. */
export const closeLarge = (): void => replaceSearch((q) => q.delete(LARGE))

/** The link that opens the page with this panel on all of it. */
export const largeLink = (id: string): string => {
  const q = new URLSearchParams(location.search)
  q.set(LARGE, id)
  return `${location.origin}${location.pathname}?${q.toString()}${location.hash}`
}
