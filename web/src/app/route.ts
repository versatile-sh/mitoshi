import { useSyncExternalStore } from 'react'

export type Route =
  | { name: 'runs'; repo: string }
  | { name: 'run'; repo: string; id: number; attempt: number }

export const parseRoute = (hash: string, fallbackRepo: string): Route => {
  const parts = hash.replace(/^#\/?/, '').split('/').filter(Boolean).map(decodeURIComponent)
  if (parts[0] === 'run' && parts.length >= 4) {
    const id = Number(parts[3])
    const attempt = Number(parts[4] ?? 0)
    if (Number.isSafeInteger(id))
      return {
        name: 'run',
        repo: `${parts[1]}/${parts[2]}`,
        id,
        attempt: Number.isSafeInteger(attempt) ? attempt : 0,
      }
  }
  if (parts[0] === 'runs' && parts.length >= 3) return { name: 'runs', repo: `${parts[1]}/${parts[2]}` }
  return { name: 'runs', repo: fallbackRepo }
}

export const href = (r: Route): string =>
  r.name === 'run' ? `#/run/${r.repo}/${r.id}/${r.attempt}` : `#/runs/${r.repo}`

const subscribe = (cb: () => void) => {
  addEventListener('hashchange', cb)
  return () => removeEventListener('hashchange', cb)
}

export const useHash = (): string => useSyncExternalStore(subscribe, () => location.hash)
