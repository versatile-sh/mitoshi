import { useSyncExternalStore } from 'react'

export type Route =
  | { name: 'overview' }
  | { name: 'runs'; repo: string }
  | { name: 'run'; repo: string; id: number; attempt: number }
  | { name: 'prs'; repo: string }
  | { name: 'pr'; repo: string; number: number }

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
  if (parts[0] === 'runs')
    return { name: 'runs', repo: parts.length >= 3 ? `${parts[1]}/${parts[2]}` : fallbackRepo }
  if (parts[0] === 'prs')
    return { name: 'prs', repo: parts.length >= 3 ? `${parts[1]}/${parts[2]}` : fallbackRepo }
  if (parts[0] === 'pr' && parts.length >= 4) {
    const number = Number(parts[3])
    if (Number.isSafeInteger(number)) return { name: 'pr', repo: `${parts[1]}/${parts[2]}`, number }
  }
  return { name: 'overview' }
}

export const href = (r: Route): string => {
  switch (r.name) {
    case 'overview':
      return '#/'
    case 'run':
      return `#/run/${r.repo}/${r.id}/${r.attempt}`
    case 'prs':
      return `#/prs/${r.repo}`
    case 'pr':
      return `#/pr/${r.repo}/${r.number}`
    default:
      return `#/runs/${r.repo}`
  }
}

const subscribe = (cb: () => void) => {
  addEventListener('hashchange', cb)
  return () => removeEventListener('hashchange', cb)
}

export const useHash = (): string => useSyncExternalStore(subscribe, () => location.hash)
