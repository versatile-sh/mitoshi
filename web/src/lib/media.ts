import { useCallback, useSyncExternalStore } from 'react'

/** Whether the window matches a media query, kept current while it is resized. */
export const useMedia = (query: string): boolean => {
  const subscribe = useCallback(
    (cb: () => void) => {
      const list = matchMedia(query)
      list.addEventListener('change', cb)
      return () => list.removeEventListener('change', cb)
    },
    [query],
  )
  return useSyncExternalStore(
    subscribe,
    () => matchMedia(query).matches,
    () => false,
  )
}

/** Whether a window has room for lists that scroll in their panels under a page's figures. Without it the panels are whole and the page scrolls. */
export const useRoomForLists = (): boolean => useMedia('(min-width: 64rem) and (min-height: 58rem)')
