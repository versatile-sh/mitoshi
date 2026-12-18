import { go } from '../../app/navigate'
import { readStored, writeStored } from '../../app/persist'
import { createExternalStore, useExternalStore } from '../../lib/externalStore'

export type SetupState = { dismissed: boolean; confirmed: string[] }

export const SETUP_KEY = 'mitoshi-setup'

const fresh = (): SetupState => ({ dismissed: false, confirmed: [] })

export const parseSetup = (raw: string | null): SetupState => {
  if (!raw) return fresh()
  try {
    const v: unknown = JSON.parse(raw)
    if (typeof v !== 'object' || v === null) return fresh()
    const dismissed = 'dismissed' in v && v.dismissed === true
    const confirmed =
      'confirmed' in v && Array.isArray(v.confirmed)
        ? v.confirmed.filter((x): x is string => typeof x === 'string')
        : []
    return { dismissed, confirmed }
  } catch {
    return fresh()
  }
}

const store = createExternalStore<SetupState>(parseSetup(readStored(SETUP_KEY)))

const update = (edit: (s: SetupState) => SetupState): void => {
  store.update(edit)
  writeStored(SETUP_KEY, JSON.stringify(store.get()))
}

export const useSetupState = (): SetupState => useExternalStore(store)

export const dismissSetup = (): void => update((s) => ({ ...s, dismissed: true }))

export const reopenSetup = (): void => update((s) => ({ ...s, dismissed: false }))

/** Brings the setup guide back and scrolls Home to it. */
export const showSetupGuide = (): void => {
  reopenSetup()
  go('#/?panel=setup-guide')
}

export const confirmStep = (id: string, done: boolean): void =>
  update((s) => ({
    ...s,
    confirmed: done ? [...new Set([...s.confirmed, id])] : s.confirmed.filter((x) => x !== id),
  }))
