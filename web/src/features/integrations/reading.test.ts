import { describe, expect, it } from 'vite-plus/test'
import type { RunSource } from './read'
import { hookAnswer, hookIsFine, readings } from './reading'
import type { HookResult, HookStatus, RepoHook } from './webhooks'

const now = Date.parse('2026-12-19T10:10:00Z')

const source = (repo: string, over: Partial<RunSource> = {}): RunSource => ({
  repo,
  source: 'polling',
  state: 'active',
  lastDelivery: null,
  pollIntervalS: null,
  callsPerHour: 0,
  billedPerHour: 0,
  conditionalPerHour: 0,
  cacheHitsPerHour: 0,
  rateLimitLow: false,
  ...over,
})

const hook = (repo: string, status: HookStatus, lastDelivery: string | null = null): RepoHook => ({
  repo,
  status,
  lastDelivery,
  accepted: 0,
  rejected: 0,
  mismatches: 0,
  lastMismatchAt: null,
  pollIntervalS: null,
})

const how = (r: RunSource, h?: RepoHook, onDemand = false): string =>
  readings([r], h ? [h] : [], { now, onDemand })[0]?.how ?? ''

describe('how a repository is read', () => {
  it('names the events of GitHub, and what is wrong with them', () => {
    const at = '2026-12-19T10:00:00Z'
    const hooked = source('o/r', { source: 'webhook', state: 'webhook', pollIntervalS: 600 })
    expect(how(hooked, hook('o/r', 'healthy', at))).toBe('GitHub sends its events, the last one 10 min ago.')
    expect(how(source('o/r'), hook('o/r', 'stale', at))).toBe(
      'The last event came 10 min ago, so GitHub is asked again.',
    )
    expect(how(source('o/r'), hook('o/r', 'misconfigured'))).toContain('another secret')
  })

  it('says how often GitHub is asked, or that it waits for the person', () => {
    expect(how(source('o/r', { pollIntervalS: 15 }))).toBe('GitHub is asked every 15 seconds.')
    expect(how(source('o/r', { pollIntervalS: 600 }))).toBe('GitHub is asked every 10 minutes.')
    expect(how(source('o/r'), undefined, true)).toBe('Read when you open a page or refresh.')
    expect(how(source('o/r', { state: 'no-actions' }))).toContain('no workflow')
    expect(how(source('o/r', { rateLimitLow: true, pollIntervalS: 60 }))).toContain('few GitHub requests')
  })

  it('puts the repositories with a trouble first, then goes by name', () => {
    const all = readings(
      [source('o/c'), source('o/b'), source('o/a'), source('o/d')],
      [hook('o/c', 'stale'), hook('o/d', 'misconfigured')],
      { now, onDemand: false },
    )
    expect(all.map((r) => r.repo)).toEqual(['o/d', 'o/c', 'o/a', 'o/b'])
  })

  it('counts only the requests that were used, and explains the rest', () => {
    const [r] = readings(
      [source('o/r', { billedPerHour: 2, conditionalPerHour: 300, cacheHitsPerHour: 1 })],
      [],
      {
        now,
        onDemand: true,
      },
    )
    expect(r?.requests).toBe(2)
    expect(r?.detail).toBe('300 more questions had no news and used none. 1 answer came from the store.')
  })
})

describe('what GitHub said about the events', () => {
  const result: HookResult = {
    scope: 'o/r',
    action: 'created',
    hookId: 9,
    found: true,
    active: true,
    missingEvents: [],
    lastStatus: '',
    lastStatusCode: 0,
    pingSent: true,
  }

  it('is a sentence for each thing that matters', () => {
    expect(hookAnswer(result)).toBe('Set up. A test event is on its way.')
    expect(
      hookAnswer({
        ...result,
        action: '',
        active: false,
        missingEvents: ['push'],
        lastStatusCode: 401,
        pingSent: false,
      }),
    ).toBe(
      'It is set up. It is switched off at GitHub. GitHub does not send push. This server answered the last event with 401.',
    )
    expect(hookAnswer({ ...result, found: false })).toBe('GitHub sends nothing to this server yet.')
  })

  it('is fine only while nothing is missing', () => {
    expect(hookIsFine(result)).toBe(true)
    expect(hookIsFine({ ...result, active: false })).toBe(false)
    expect(hookIsFine({ ...result, lastStatusCode: 401 })).toBe(false)
  })
})
