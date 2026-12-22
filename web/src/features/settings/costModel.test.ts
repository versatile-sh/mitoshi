import { describe, expect, it } from 'vite-plus/test'
import {
  changedPrices,
  dollarsOf,
  draftOf,
  isStale,
  microsOf,
  readCostDoc,
  toPut,
  type CostPrices,
} from './costModel'

const prices: CostPrices = {
  currency: 'USD',
  classes: {
    linux: { multiplier: 1, rateMicros: 6000 },
    windows: { multiplier: 2, rateMicros: 10000 },
    macos: { multiplier: 10, rateMicros: 62000 },
  },
  selfHostedRateMicros: 0,
}

describe('dollars and micro-units', () => {
  it('converts both ways with integers only', () => {
    expect(dollarsOf(6000)).toBe('0.006')
    expect(dollarsOf(252000)).toBe('0.252')
    expect(dollarsOf(0)).toBe('0')
    expect(dollarsOf(1_500_000)).toBe('1.5')
    expect(microsOf('0.006')).toBe(6000)
    expect(microsOf('0.000001')).toBe(1)
    expect(microsOf('1')).toBe(1_000_000)
    expect(microsOf('.5')).toBeNull()
    expect(microsOf('-1')).toBeNull()
    expect(microsOf('0.0000001')).toBeNull()
    expect(microsOf('abc')).toBeNull()
  })
  it('round-trips every list price without float error', () => {
    for (const m of [5000, 14000, 62000, 77000, 322000, 552000, 1]) expect(microsOf(dollarsOf(m))).toBe(m)
  })
})

describe('toPut', () => {
  it('builds the update body from the draft', () => {
    const d = draftOf(prices)
    d.classes['linux'] = { multiplier: '3', rate: '0.007' }
    d.self = '0.002'
    const built = toPut(4, 'USD', d)
    expect(built.errors).toEqual({})
    expect(built.put?.version).toBe(4)
    expect(built.put?.prices.classes['linux']).toEqual({ multiplier: 3, rate_micros: 7000 })
    expect(built.put?.prices.self_hosted_rate_micros).toBe(2000)
  })
  it('names each field that is not a valid number and builds nothing', () => {
    const d = draftOf(prices)
    d.classes['linux'] = { multiplier: '0', rate: '-1' }
    d.classes['windows'] = { multiplier: '2', rate: '11' }
    d.self = 'x'
    const built = toPut(1, 'USD', d)
    expect(built.put).toBeNull()
    expect(Object.keys(built.errors).toSorted()).toEqual([
      'linux.multiplier',
      'linux.rate',
      'self',
      'windows.rate',
    ])
  })
})

describe('changedPrices', () => {
  it('counts the rows that differ from the saved table, whatever changed in them', () => {
    const d = draftOf(prices)
    expect(changedPrices(prices, d)).toBe(0)
    expect(changedPrices(prices, { ...d, self: '0.001' })).toBe(1)
    expect(
      changedPrices(prices, {
        self: '0.001',
        classes: { ...d.classes, macos: { multiplier: '9', rate: '0.063' } },
      }),
    ).toBe(2)
  })
})

describe('readCostDoc', () => {
  it('reads the document with its defaults date and history', () => {
    const doc = readCostDoc({
      version: 2,
      digest: 'ab',
      persisted: true,
      micros_per_unit: 1000000,
      prices: {
        currency: 'USD',
        classes: { linux: { multiplier: 1, rate_micros: 6000 } },
        self_hosted_rate_micros: 0,
      },
      defaults: { currency: 'USD', classes: {}, self_hosted_rate_micros: 0 },
      defaults_as_of: '2026-12-18',
      defaults_source: 'https://example.test/prices',
      versions: [{ version: 2, digest: 'ab', actor: 'ana', created_at: '2026-12-19T10:00:00Z' }],
    })
    expect(doc?.defaultsAsOf).toBe('2026-12-18')
    expect(doc?.prices.classes['linux']?.rateMicros).toBe(6000)
    expect(doc?.versions[0]?.actor).toBe('ana')
    expect(readCostDoc(null)).toBeNull()
  })
})

describe('isStale', () => {
  it('recognises the version conflict', () => {
    expect(isStale(409, 'the price table changed since you loaded it; reload and retry')).toBe(true)
    expect(isStale(500, 'changed since')).toBe(false)
  })
})
