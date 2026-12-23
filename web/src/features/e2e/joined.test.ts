import { describe, expect, it } from 'vite-plus/test'
import { causesOf, specRows } from './derive'
import { addTotals, joinRuns } from './joined'
import { ALL_TOOLS } from './stacks'
import { e2eRun, e2eTest, totals } from './testData'

const go = e2eRun({
  framework: 'go',
  unavailable: ['media', 'not_run', 'shards'],
  totals: totals({ tests: 3, passed: 1, failed: 1, flaky: 1, not_run: null }),
  tests: [e2eTest({ id: 'g', framework: 'go', spec: 'ex.com/net', outcome: 'failed' })],
  failure_groups: [{ id: 'x', message: 'boom', others: {}, count: 1, tests: ['g'], framework: 'go' }],
  tests_cut: 2,
})
const pytest = e2eRun({
  framework: 'pytest',
  limited: true,
  unavailable: ['media', 'not_run', 'start_times'],
  totals: totals({ tests: 2, passed: 1, failed: 1, flaky: null, not_run: null }),
  tests: [e2eTest({ id: 'p', framework: 'pytest', spec: 'tests/a.py', outcome: 'failed' })],
})

describe('addTotals', () => {
  it('adds what the tools tell, and never turns what none tells into a zero', () => {
    expect(addTotals([go.totals, pytest.totals])).toEqual({
      tests: 5,
      passed: 2,
      failed: 2,
      flaky: 1,
      skipped: 0,
      not_run: null,
    })
    expect(addTotals([]).flaky).toBeNull()
  })
})

const at = (framework: string) => ({
  framework,
  path: 'a.test.ts',
  project: '',
  shards: [],
  duration_ms: 1,
  totals: totals({ tests: 1, passed: 1 }),
  not_run_reason: '',
  from_attempt: 0,
})

describe('joinRuns', () => {
  const all = joinRuns([go, pytest])

  it('is one run with the tests of every tool, and lacks only what they all lack', () => {
    expect(all.framework).toBe(ALL_TOOLS)
    expect(all.tests.map((t) => t.framework)).toEqual(['go', 'pytest'])
    expect(all.unavailable).toEqual(['media', 'not_run'])
    expect(all.limited).toBe(false)
    expect(all.tests_cut).toBe(2)
    expect(all.duration_ms).toBeNull()
  })

  it('gives the tests without a message a cause for each tool', () => {
    expect(causesOf(all.failure_groups, all.tests).map((c) => [c.framework, c.id])).toEqual([
      ['go', 'x'],
      ['pytest', ''],
    ])
  })

  it('keeps a file that two tools have apart', () => {
    expect(specRows([at('jest'), at('vitest')], {}).map((s) => s.framework)).toEqual(['jest', 'vitest'])
  })
})
