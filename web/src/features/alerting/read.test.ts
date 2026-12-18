import { describe, expect, it } from 'vite-plus/test'
import { readRules, readSinks } from './read'

describe('readRules', () => {
  it('returns null when the server sends no rules', () => {
    expect(readRules({})).toBeNull()
  })

  it.each([
    ['keeps a known severity', { id: 'PAR001', severity: 'high' }, 'high'],
    ['drops an unknown severity', { id: 'X', severity: 'severe' }, null],
  ])('%s', (_name, rule, want) => {
    expect(readRules({ rules: [rule] })?.[0]?.severity).toBe(want)
  })

  it.each([
    ['key and value', { threshold_key: 'shard_ratio', threshold: 1.25 }, 'shard_ratio 1.25'],
    ['value only', { threshold: 60 }, '60'],
    ['none', {}, ''],
  ])('threshold with %s', (_name, extra, want) => {
    expect(readRules({ rules: [{ id: 'A', ...extra }] })?.[0]?.threshold).toBe(want)
  })

  it('enables a rule unless it says false and skips junk entries', () => {
    const rows = readRules({ rules: [{ id: 'A' }, { id: 'B', enabled: false }, 'junk'] })
    expect(rows?.map((r) => r.enabled)).toEqual([true, false])
  })
})

describe('readSinks', () => {
  it('maps known kinds and keeps unknown kind text', () => {
    const rows = readSinks({
      sinks: [
        { id: 'a', kind: 'webhook' },
        { id: 'b', kind: 'slack' },
      ],
    })
    expect(rows?.map((r) => [r.kind, r.kindText])).toEqual([
      ['webhook', 'Webhook'],
      [null, 'slack'],
    ])
  })

  it('reads a last delivery only with a valid time', () => {
    const rows = readSinks({
      sinks: [
        { id: 'a', last_delivery: { at: '2026-12-18T15:00:00Z', status: 'ok' } },
        { id: 'b', last_delivery: { at: 'nope', status: 'ok' } },
        { id: 'c', last_delivery: { at: '2026-12-18T15:00:00Z', status: 'failed' } },
      ],
    })
    expect(rows?.map((r) => r.last?.ok ?? null)).toEqual([true, null, false])
  })
})
