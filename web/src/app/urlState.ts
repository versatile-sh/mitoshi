import { useSyncExternalStore } from 'react'

const hearers = new Set<() => void>()

const tell = (): void => {
  for (const hear of hearers) hear()
}

if (typeof window !== 'undefined') addEventListener('popstate', tell)

/** Calls `hear` at each change of the query string. Returns how to stop. */
export const onSearch = (hear: () => void) => {
  hearers.add(hear)
  return () => {
    hearers.delete(hear)
  }
}

/** The current `location.search`, shared by every URL-backed setting (time range, refresh, variables). */
export const useSearch = (): string => useSyncExternalStore(onSearch, () => location.search)

/** Rewrites the query string in place, keeping the path and the hash, and wakes every `useSearch` reader. */
export const replaceSearch = (edit: (q: URLSearchParams) => void): void => {
  const q = new URLSearchParams(location.search)
  edit(q)
  const s = q.toString()
  history.replaceState(history.state, '', `${location.pathname}${s ? `?${s}` : ''}${location.hash}`)
  tell()
}
