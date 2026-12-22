import { useSyncExternalStore } from 'react'

export type ExternalStore<T> = {
  get: () => T
  set: (next: T) => void
  update: (edit: (prev: T) => T) => void
  subscribe: (listener: () => void) => () => void
}

/** A tiny observable value for state shared by components that no common parent owns. */
export const createExternalStore = <T>(initial: T): ExternalStore<T> => {
  let value = initial
  const listeners = new Set<() => void>()
  const set = (next: T): void => {
    if (Object.is(next, value)) return
    value = next
    for (const l of listeners) l()
  }
  return {
    get: () => value,
    set,
    update: (edit) => set(edit(value)),
    subscribe: (listener) => {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
  }
}

export const useExternalStore = <T>(store: ExternalStore<T>): T =>
  useSyncExternalStore(store.subscribe, store.get, store.get)
