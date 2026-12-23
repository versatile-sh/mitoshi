import { describe, expect, it } from 'vite-plus/test'
import type { LiveSpec, LiveTrouble } from './liveResults'
import { cutRows, FEW, isSameSpec, MAX_ROWS, rowsIn, sizeOf, STEP } from './liveRows'

const test = (key: string): LiveTrouble => ({
  key,
  title_path: [key],
  project: '',
  outcome: 'failed',
  duration_ms: null,
  retries: null,
  pictures: null,
  test: null,
})

const spec = (name: string, tests = 0, whole = false): LiveSpec => ({
  key: name,
  spec: name,
  job: 1,
  machine: 'e2e',
  outcome: tests > 0 || whole ? 'failed' : 'passed',
  duration_ms: null,
  at: null,
  from_attempt: 0,
  whole,
  tests: Array.from({ length: tests }, (_, i) => test(`${name} ${i}`)),
})

const drawn = (specs: readonly LiveSpec[]): string[] => specs.map((s) => `${s.spec}+${s.tests.length}`)

describe('cutRows', () => {
  const all = [spec('a', 2), spec('b', 0, true), spec('c', 3)]

  it('keeps a list that fits as it is', () => {
    const { specs, left } = cutRows(all, 9)
    expect(specs).toEqual(all)
    expect(left).toEqual({ rows: 0, specs: 0, tests: 0 })
  })

  it('cuts the tests of the last spec file that fits', () => {
    const { specs, left } = cutRows(all, 7)
    expect(drawn(specs)).toEqual(['a+2', 'b+0', 'c+1'])
    expect(left).toEqual({ rows: 2, specs: 0, tests: 2 })
  })

  it('never splits a file from the reason that it failed as a whole', () => {
    const { specs, left } = cutRows(all, 4)
    expect(drawn(specs)).toEqual(['a+2'])
    expect(left).toEqual({ rows: 6, specs: 2, tests: 3 })
  })

  it('never has more rows than it was given, however many tests one file has', () => {
    const { specs, left } = cutRows([spec('a', 9000), spec('b')], MAX_ROWS)
    expect(rowsIn(specs)).toBe(MAX_ROWS)
    expect(left).toEqual({ rows: 9002 - MAX_ROWS, specs: 1, tests: 9001 - MAX_ROWS })
  })
})

describe('sizeOf', () => {
  it('starts with one step', () => {
    expect(sizeOf(20, 0)).toBe(STEP)
    expect(sizeOf(300, 300 - STEP)).toBe(STEP)
  })

  it('grows with the rows that arrive, so that none of those in view leaves', () => {
    expect(sizeOf(307, 300 - STEP)).toBe(STEP + 7)
  })

  it('starts with a few where the page scrolls past the list, and adds a step to them', () => {
    expect(sizeOf(300, 300 - FEW, FEW)).toBe(FEW)
    expect(sizeOf(300, 300 - FEW - STEP, FEW)).toBe(FEW + STEP)
  })

  it('stops at the most rows a page may hold', () => {
    expect(sizeOf(90_000, 0)).toBe(MAX_ROWS)
  })
})

describe('isSameSpec', () => {
  it('knows a result that came again, and any part of it that changed', () => {
    const seen = spec('a', 2)
    const [first, second] = spec('a', 2).tests
    expect(isSameSpec(seen, spec('a', 2))).toBe(true)
    expect(isSameSpec(seen, { ...seen, duration_ms: 12 })).toBe(false)
    expect(first && isSameSpec(seen, { ...seen, tests: [first] })).toBe(false)
    expect(first && second && isSameSpec(seen, { ...seen, tests: [{ ...first, test: 'x' }, second] })).toBe(
      false,
    )
  })
})
