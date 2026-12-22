import { describe, expect, it } from 'vite-plus/test'
import { readComparison, readPullTests } from './compareRead'

const row = {
  id: 'a',
  spec: 'tests/cart.spec.ts',
  project: 'chromium',
  title_path: ['Cart', 'adds an item'],
  outcome: 'failed',
  base_outcome: 'passed',
  duration_ms: 120,
  base_duration_ms: 90,
  failure: 'new',
  spec_changed: true,
  error: 'Error: got 2',
}

const tool = {
  framework: 'cypress',
  base: {
    run_id: 70,
    run_attempt: 2,
    run_number: 41,
    sha: 'abc',
    at: '2026-12-20T10:00:00Z',
    duration_ms: null,
    totals: { tests: 4, passed: 4, failed: 0, flaky: null, skipped: 0, not_run: null },
    gaps: ['too_large'],
  },
  gaps: [],
  duration_ms: 34000,
  totals: { tests: 5, passed: 4, failed: 1, flaky: 0, skipped: 0, not_run: 0 },
  failed: { new: { count: 1, partial: true, tests: [row] }, known: null, unknown: null, fixed: null },
  flaky: { new: null, known: null, unknown: null, gone: null },
  added: null,
  removed: { count: 1, tests: [{ ...row, outcome: undefined, duration_ms: null, base_outcome: 'skipped' }] },
  changed: null,
}

const body = {
  repo: 'o/r',
  run_id: 71,
  run_attempt: 1,
  workflow: 'e2e',
  running: true,
  base_branch: 'main',
  pull_request: 7,
  runs: [tool],
  coverage: [{ reason: 'missing_shard', shard: 3, count: 1 }],
  can_read_detail: true,
}

describe('readComparison', () => {
  it('keeps a list that nobody knows apart from an empty one', () => {
    const [read] = readComparison(body).runs
    expect(read?.failed.new).toMatchObject({ count: 1, partial: true })
    expect([read?.failed.fixed, read?.added, read?.changed, read?.flaky.new]).toEqual([
      null,
      null,
      null,
      null,
    ])
    expect(readComparison({ runs: [{ added: { count: 0, tests: [] } }] }).runs[0]?.added).toEqual({
      count: 0,
      partial: false,
      tests: [],
    })
  })

  it('reads the base with what its report cannot tell', () => {
    const base = readComparison(body).runs[0]?.base
    expect(base).toMatchObject({
      run_id: 70,
      run_attempt: 2,
      run_number: 41,
      duration_ms: null,
      gaps: ['too_large'],
    })
    expect(base?.totals).toMatchObject({ tests: 4, flaky: null, not_run: null })
    expect(readComparison({ runs: [{ base: null, no_base: 'no_run' }] }).runs[0]).toMatchObject({
      base: null,
      no_base: 'no_run',
    })
  })

  it('says of each side of a test whether it has a result', () => {
    const [read] = readComparison(body).runs
    expect(read?.failed.new?.tests[0]).toMatchObject({
      outcome: 'failed',
      base_outcome: 'passed',
      failure: 'new',
      spec_changed: true,
      from_attempt: 0,
      added: false,
      error: 'Error: got 2',
    })
    expect(read?.removed?.tests[0]).toMatchObject({
      outcome: null,
      duration_ms: null,
      base_outcome: 'skipped',
    })
  })

  it('reads the run with its coverage and what the reader may see', () => {
    const read = readComparison(body)
    expect(read).toMatchObject({
      run_id: 71,
      running: true,
      base_branch: 'main',
      pull_request: 7,
      can_read_detail: true,
    })
    expect(read.coverage[0]).toMatchObject({ reason: 'missing_shard', shard: 3 })
  })

  it.each([null, 'x', 7, [], { runs: 'x' }, { runs: [null, 3] }])('makes nothing up from %j', (bad) => {
    expect(readComparison(bad).runs).toEqual([])
  })
})

describe('readPullTests', () => {
  it('counts the runs that are not read yet', () => {
    const read = readPullTests({
      repo: 'o/r',
      number: 7,
      sha: 'f',
      runs: [body],
      reading: 1,
      looking: 2,
      not_read: 3,
    })
    expect(read).toMatchObject({ number: 7, reading: 1, looking: 2, not_read: 3 })
    expect(read.runs[0]?.runs[0]?.framework).toBe('cypress')
  })

  it('has no run when the answer has none', () => {
    expect(readPullTests({ runs: null }).runs).toEqual([])
  })
})
