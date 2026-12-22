import { useSyncExternalStore } from 'react'

export type DraftStore<T> = {
  use: () => T
  edit: (change: (draft: T) => T) => void
  clear: () => void
}

/** Keeps what was typed and not saved while the person looks at another tab; one store per form. */
export const draftStore = <T>(empty: T): DraftStore<T> => {
  let draft = empty
  const listeners = new Set<() => void>()
  const publish = (next: T): void => {
    draft = next
    for (const l of listeners) l()
  }
  const subscribe = (listener: () => void): (() => void) => {
    listeners.add(listener)
    return () => {
      listeners.delete(listener)
    }
  }
  return {
    use: () =>
      useSyncExternalStore(
        subscribe,
        () => draft,
        () => empty,
      ),
    edit: (change) => publish(change(draft)),
    clear: () => publish(empty),
  }
}
