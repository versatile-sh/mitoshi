import { useSyncExternalStore } from 'react'
import { readStored, writeStored } from '../app/persist'

export type Density = 'comfortable' | 'compact'
export type DurationFormat = 'short' | 'clock' | 'seconds'

export type Prefs = {
  density: Density
  timezone: string
  numberLocale: string
  durationFormat: DurationFormat
  range: string | null
  refresh: string | null
  requests: 'shown' | 'hidden'
  notices: 'page' | 'browser'
}

export const PREF_KEYS = {
  density: 'mitoshi-density',
  timezone: 'mitoshi-timezone',
  numberLocale: 'mitoshi-numbers',
  durationFormat: 'mitoshi-duration',
  range: 'mitoshi-range',
  refresh: 'mitoshi-refresh',
  requests: 'mitoshi-requests',
  notices: 'mitoshi-notices',
} as const

export const NUMBER_LOCALES = ['auto', 'en-US', 'pt-BR', 'de-DE', 'fr-FR'] as const
export const DURATION_FORMATS: readonly DurationFormat[] = ['short', 'clock', 'seconds']

const validZone = (z: string): boolean => {
  try {
    return Intl.DateTimeFormat('en', { timeZone: z }).resolvedOptions().timeZone !== ''
  } catch {
    return false
  }
}

export const readPrefs = (get: (key: string) => string | null = readStored): Prefs => {
  const density = get(PREF_KEYS.density)
  const zone = get(PREF_KEYS.timezone)
  const locale = get(PREF_KEYS.numberLocale)
  const dur = get(PREF_KEYS.durationFormat)
  return {
    density: density === 'compact' ? 'compact' : 'comfortable',
    timezone: zone && zone !== 'local' && validZone(zone) ? zone : 'local',
    numberLocale: NUMBER_LOCALES.find((l) => l === locale) ?? 'auto',
    durationFormat: DURATION_FORMATS.find((f) => f === dur) ?? 'short',
    range: get(PREF_KEYS.range),
    refresh: get(PREF_KEYS.refresh),
    requests: get(PREF_KEYS.requests) === 'hidden' ? 'hidden' : 'shown',
    notices: get(PREF_KEYS.notices) === 'browser' ? 'browser' : 'page',
  }
}

let snapshot: Prefs = readPrefs()
const listeners = new Set<() => void>()

const publish = (): void => {
  snapshot = readPrefs()
  if (typeof document !== 'undefined') document.documentElement.dataset.density = snapshot.density
  for (const l of listeners) l()
}

if (typeof addEventListener === 'function') addEventListener('storage', publish)

export const getPrefs = (): Prefs => snapshot

export const setPref = <K extends keyof Prefs>(key: K, value: Prefs[K]): void => {
  const isDefault =
    value === 'local' ||
    value === 'auto' ||
    value === 'short' ||
    value === 'comfortable' ||
    value === 'shown' ||
    value === 'page'
  const stored = typeof value === 'string' && !isDefault ? value : null
  writeStored(PREF_KEYS[key], stored)
  publish()
}

export const resetPrefs = (): void => {
  for (const k of Object.values(PREF_KEYS)) writeStored(k, null)
  publish()
}

const subscribe = (cb: () => void): (() => void) => {
  listeners.add(cb)
  return () => listeners.delete(cb)
}

/** The display preferences of this browser; re-renders when one changes. */
export const usePrefs = (): Prefs => useSyncExternalStore(subscribe, getPrefs, getPrefs)

export const localeOf = (p: Prefs): string | undefined =>
  p.numberLocale === 'auto' ? undefined : p.numberLocale

export const fixed = (v: number, digits: number): string => {
  const p = getPrefs()
  if (p.numberLocale === 'auto') return v.toFixed(digits)
  return v.toLocaleString(p.numberLocale, { minimumFractionDigits: digits, maximumFractionDigits: digits })
}
