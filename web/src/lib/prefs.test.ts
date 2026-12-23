import { describe, expect, it } from 'vite-plus/test'
import { changedPrefs, PREF_KEYS, readPrefs } from './prefs'

const from = (values: Record<string, string>) => (key: string) => values[key] ?? null

describe('readPrefs', () => {
  it('uses defaults when nothing is stored', () => {
    expect(readPrefs(from({}))).toEqual({
      density: 'comfortable',
      timezone: 'local',
      numberLocale: 'auto',
      durationFormat: 'short',
      range: null,
      refresh: null,
      requests: 'shown',
      notices: 'page',
      cacheHits: 'hidden',
    })
  })

  it('reads stored values', () => {
    const prefs = readPrefs(
      from({
        [PREF_KEYS.density]: 'compact',
        [PREF_KEYS.timezone]: 'America/Sao_Paulo',
        [PREF_KEYS.numberLocale]: 'pt-BR',
        [PREF_KEYS.durationFormat]: 'clock',
        [PREF_KEYS.range]: '7d',
        [PREF_KEYS.refresh]: '30s',
        [PREF_KEYS.requests]: 'hidden',
        [PREF_KEYS.notices]: 'browser',
        [PREF_KEYS.cacheHits]: 'shown',
      }),
    )
    expect(prefs).toEqual({
      density: 'compact',
      timezone: 'America/Sao_Paulo',
      numberLocale: 'pt-BR',
      durationFormat: 'clock',
      range: '7d',
      refresh: '30s',
      requests: 'hidden',
      notices: 'browser',
      cacheHits: 'shown',
    })
  })

  it('falls back on values it does not know', () => {
    const prefs = readPrefs(
      from({
        [PREF_KEYS.density]: 'huge',
        [PREF_KEYS.timezone]: 'Mars/Olympus',
        [PREF_KEYS.numberLocale]: 'xx-XX',
        [PREF_KEYS.durationFormat]: 'words',
        [PREF_KEYS.requests]: 'maybe',
      }),
    )
    expect(prefs).toMatchObject({
      density: 'comfortable',
      timezone: 'local',
      numberLocale: 'auto',
      durationFormat: 'short',
      requests: 'shown',
      notices: 'page',
      cacheHits: 'hidden',
    })
  })
})

describe('changedPrefs', () => {
  const prefs = readPrefs(from({ [PREF_KEYS.density]: 'compact', [PREF_KEYS.notices]: 'browser' }))

  it('counts the choices that differ from how they came, only among the ones named', () => {
    expect(changedPrefs(prefs, ['density', 'range'])).toBe(1)
    expect(changedPrefs(prefs, ['density', 'notices'])).toBe(2)
    expect(changedPrefs(readPrefs(from({})), ['density', 'notices'])).toBe(0)
  })
})
