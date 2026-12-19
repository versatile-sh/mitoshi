import { useSyncExternalStore } from 'react'
import { readStored, writeStored } from '../app/persist'

const KEY = 'mitoshi-nav-sections'

type Stored = Readonly<Record<string, boolean>>

const listeners = new Set<() => void>()

const read = (): Stored => {
  const raw = readStored(KEY)
  if (!raw) return {}
  try {
    const v: unknown = JSON.parse(raw)
    if (typeof v !== 'object' || v === null) return {}
    return Object.fromEntries(
      Object.entries(v).filter((e): e is [string, boolean] => typeof e[1] === 'boolean'),
    )
  } catch {
    return {}
  }
}

let cache: Stored = read()

const subscribe = (cb: () => void) => {
  listeners.add(cb)
  return () => {
    listeners.delete(cb)
  }
}

/** The stored open or closed choice of each collapsible sidebar section. */
export const useSectionChoices = (): Stored => useSyncExternalStore(subscribe, () => cache)

/** A section is open when it holds the active page, or when the saved choice says so; with no choice saved it is open. */
export const isSectionOpen = (choices: Stored, id: string, activeSection: string | undefined): boolean =>
  id === activeSection || (choices[id] ?? true)

export const setSectionOpen = (id: string, open: boolean): void => {
  cache = { ...cache, [id]: open }
  writeStored(KEY, JSON.stringify(cache))
  for (const l of listeners) l()
}
