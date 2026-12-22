import { useSyncExternalStore } from 'react'

export type Viewport = 'wide' | 'mid' | 'narrow'

const WIDE = '(min-width: 80rem)'
const MID = '(min-width: 48rem)'

const subscribe = (cb: () => void) => {
  const queries = [matchMedia(WIDE), matchMedia(MID)]
  for (const q of queries) q.addEventListener('change', cb)
  return () => {
    for (const q of queries) q.removeEventListener('change', cb)
  }
}

const snapshot = (): Viewport =>
  matchMedia(WIDE).matches ? 'wide' : matchMedia(MID).matches ? 'mid' : 'narrow'

export const useViewport = (): Viewport => useSyncExternalStore(subscribe, snapshot, () => 'wide')
