import { describe, expect, it } from 'vite-plus/test'
import { firstSort, sortAfter, sortTests, testsOf } from './rank'
import { readTests, type TestStat } from './types'

const stat = (name: string, over: Partial<TestStat> = {}): TestStat => ({
  repo: 'o/a',
  workflow: 'ci',
  suite: 'pkg',
  name,
  runs: 10,
  failed: 0,
  skipped: 0,
  flaky: 0,
  p50_s: 1,
  p95_s: 2,
  cached: 0,
  retries: 0,
  ...over,
})

const names = (tests: readonly TestStat[]): string[] => tests.map((t) => t.name)

describe('testsOf', () => {
  const slow = stat('slow', { p95_s: 40 })
  const both = stat('both', { p95_s: 30, failed: 3 })
  const flaky = stat('flaky', { flaky: 2 })

  it('has a test that is in several rankings once', () => {
    const report = { ...readTests({}), slowest: [slow, both], failing: [both], flaky: [flaky] }
    expect(names(testsOf(report))).toEqual(['slow', 'both', 'flaky'])
  })

  it('keeps tests of one name apart by suite and project', () => {
    const other = [stat('slow', { suite: 'other' }), stat('slow', { project: 'firefox' })]
    expect(testsOf({ ...readTests({}), slowest: [slow, ...other] })).toHaveLength(3)
  })
})

describe('sortTests', () => {
  const tests = [stat('b', { p95_s: 5 }), stat('c', { p95_s: 9, failed: 4 }), stat('a', { p95_s: 5 })]

  it('starts with the slowest and breaks a tie by name', () => {
    expect(names(sortTests(tests, firstSort))).toEqual(['c', 'a', 'b'])
  })

  it('answers which tests fail with the same rows', () => {
    expect(names(sortTests(tests, { by: 'failed', dir: 'desc' }))[0]).toBe('c')
    expect(names(sortTests(tests, { by: 'name', dir: 'desc' }))).toEqual(['c', 'b', 'a'])
  })
})

describe('sortAfter', () => {
  it('turns the same column round', () => {
    expect(sortAfter(firstSort, 'p95')).toEqual({ by: 'p95', dir: 'asc' })
  })

  it('starts another column with its largest figure, names with A', () => {
    expect(sortAfter(firstSort, 'flaky')).toEqual({ by: 'flaky', dir: 'desc' })
    expect(sortAfter(firstSort, 'name')).toEqual({ by: 'name', dir: 'asc' })
  })
})
