import { useSyncExternalStore } from 'react'

const listeners = new Set<() => void>()

const subscribe = (cb: () => void) => {
  listeners.add(cb)
  addEventListener('popstate', cb)
  return () => {
    listeners.delete(cb)
    removeEventListener('popstate', cb)
  }
}

/** The current `location.search`, shared by every URL-backed setting (time range, refresh, variables). */
export const useSearch = (): string => useSyncExternalStore(subscribe, () => location.search)

/** Rewrites the query string in place, keeping the path and the hash, and wakes every `useSearch` reader. */
export const replaceSearch = (edit: (q: URLSearchParams) => void): void => {
  const q = new URLSearchParams(location.search)
  edit(q)
  const s = q.toString()
  history.replaceState(history.state, '', `${location.pathname}${s ? `?${s}` : ''}${location.hash}`)
  for (const l of listeners) l()
}
