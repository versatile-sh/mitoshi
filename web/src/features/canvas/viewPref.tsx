import { useSyncExternalStore } from 'react'
export type RunViewMode = 'timeline' | 'canvas'

const KEY = 'mitoshi-run-view'

const MODES: readonly RunViewMode[] = ['canvas', 'timeline']

const FALLBACK: RunViewMode = 'canvas'

const read = (): RunViewMode => {
  try {
    const stored = localStorage.getItem(KEY)
    return MODES.find((m) => m === stored) ?? FALLBACK
  } catch {
    return FALLBACK
  }
}

let current: RunViewMode = read()

const listeners = new Set<() => void>()

const subscribe = (cb: () => void): (() => void) => {
  listeners.add(cb)
  const onStorage = (e: StorageEvent) => {
    if (e.key !== KEY) return
    current = read()
    cb()
  }
  addEventListener('storage', onStorage)
  return () => {
    listeners.delete(cb)
    removeEventListener('storage', onStorage)
  }
}

export const setRunView = (v: RunViewMode): void => {
  current = v
  for (const l of listeners) l()
  try {
    localStorage.setItem(KEY, v)
  } catch {
    return
  }
}

export const useRunViewPref = (): [RunViewMode, (v: RunViewMode) => void] => [
  useSyncExternalStore(
    subscribe,
    () => current,
    () => FALLBACK,
  ),
  setRunView,
]
