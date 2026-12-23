import { useSyncExternalStore } from 'react'

export type DraftStore<T> = {
  use: () => T
  edit: (change: (draft: T) => T) => void
  clear: () => void
  /** Remembers what is typed now as what is sent; what it gives back clears the draft, unless it was edited since. */
  send: () => () => void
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
    send: () => {
      const sent = draft
      return () => {
        if (draft === sent) publish(empty)
      }
    },
  }
}

export type KeyedDrafts<T> = {
  use: () => Readonly<Record<string, T>>
  edit: (key: string, change: (draft: T | undefined) => T) => void
  drop: (...keys: string[]) => void
  /** Remembers what is typed now under these names as what is sent; what it gives back drops it. What was typed since stays, under the name that a new thing got with the save. */
  send: (...keys: string[]) => (name?: string) => void
}

/** What was typed and not saved for several things of one kind, each under its own name. */
export const keyedDrafts = <T>(): KeyedDrafts<T> => {
  let now: Readonly<Record<string, T>> = {}
  const { use, edit } = draftStore(now)
  const change = (to: (all: typeof now) => typeof now): void =>
    edit((all) => {
      now = to(all)
      return now
    })
  const without = (all: typeof now, keys: readonly string[]): typeof now =>
    Object.fromEntries(Object.entries(all).filter(([key]) => !keys.includes(key)))
  return {
    use,
    edit: (key, to) => change((all) => ({ ...all, [key]: to(all[key]) })),
    drop: (...keys) => change((all) => without(all, keys)),
    send: (...keys) => {
      const sent = now
      return (name) =>
        change((all) => {
          const since = keys.flatMap((key) => {
            const draft = all[key]
            return draft === undefined || draft === sent[key] ? [] : [[name ?? key, draft] as const]
          })
          return { ...without(all, keys), ...Object.fromEntries(since) }
        })
    },
  }
}
