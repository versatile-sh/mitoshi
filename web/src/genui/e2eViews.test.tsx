import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { E2EHistoryView, E2ERunsView, E2ERunView, E2ETestView } from './e2eViews'
import {
  isE2EHistoryResult,
  isE2ERunResult,
  isE2ERunsResult,
  isE2ETestResult,
  type E2ERunResult,
} from './guards'
import { normalizeResult } from './normalize'
import { kindOfTool, resolveResult } from './registry'

vi.stubGlobal('location', { pathname: '/', search: '' })

const html = (node: ReactNode): string => renderToStaticMarkup(node)

const zero = { tests: 0, passed: 0, failed: 0, flaky: 0, skipped: 0, not_run: 0 }

const testRow = {
  id: 'a'.repeat(32),
  outcome: 'failed',
  duration_ms: 7400,
  retries: 2,
  failure: 'new',
  untrusted: { spec: 'tests/pay.spec.ts', project: 'chromium', title: 'Checkout › pays <img src=x>' },
}

const runs = {
  runs: [
    {
      repo: 'o/r',
      run_id: 55,
      run_attempt: 1,
      at: '2026-12-20T10:00:00Z',
      framework: 'playwright',
      source: 'playwright-blob',
      limited: false,
      duration_ms: null,
      shards: { total: 3, reported: [1, 2], missing: [3] },
      totals: { ...zero, tests: 3, passed: 2, failed: 1 },
      untrusted: { workflow: 'e2e', branch: 'main', projects: 'chromium, firefox' },
    },
  ],
  total: 9,
  truncated: true,
  pass_rate: 0.5,
  flaky_rate: null,
  p50_ms: 42_000,
  coverage: {},
  notice: 'n',
}

const run = {
  repo: 'o/r',
  run_id: 55,
  run_attempt: 1,
  runs: [
    {
      framework: 'playwright',
      source: 'junit',
      limited: true,
      unavailable: ['flaky'],
      duration_ms: null,
      totals: { ...zero, tests: 3, passed: 2, failed: 1, flaky: null, not_run: null },
      shards: { total: 3, reported: [1, 2], missing: [3] },
      failure_groups: 1,
      tests: [testRow],
      matched: 30,
      truncated: true,
    },
  ],
  coverage: [],
  notice: 'n',
}

const test = {
  framework: 'playwright',
  source: 'playwright-blob',
  unavailable: [],
  test: testRow,
  attempts: [
    {
      retry: 0,
      status: 'failed',
      started_at: null,
      duration_ms: 7400,
      worker: 0,
      steps_total: 2,
      media: { image: 1, video: 1 },
      untrusted: { error: '\u001b[31mboom\u001b[39m', stack: '', file: 'a.ts', steps: 'Open\nFAILED Pay\n' },
    },
  ],
  attempts_total: 1,
  notice: 'n',
}

const stat = {
  id: 'a'.repeat(32),
  runs: 20,
  failed: 7,
  flaky: null,
  mixed_commits: 1,
  broken: true,
  quarantined: false,
  p50_ms: 8300,
  p95_ms: 9000,
  untrusted: testRow.untrusted,
}

const past = {
  run_id: 55,
  run_attempt: 1,
  sha: 'fe5dbbc1234',
  at: '2026-12-20T10:00:00Z',
  outcome: 'failed',
  duration_ms: 7400,
  retries: null,
}

const history = {
  repo: 'o/r',
  test: stat,
  results: [past, { ...past, run_id: 54, outcome: 'passed' }],
  first_failing: past,
  projects: [stat, { ...stat, id: 'b'.repeat(32) }],
  truncated: false,
  notice: 'n',
}

const payloads = { e2e_runs: runs, e2e_run: run, e2e_test: test, e2e_history: history }

describe('the browser test tools', () => {
  it('map to a kind that takes their payload once its text is lifted', () => {
    expect(kindOfTool('list_e2e_runs')).toBe('e2e_runs')
    expect(kindOfTool('get_e2e_run')).toBe('e2e_run')
    expect(kindOfTool('get_e2e_test')).toBe('e2e_test')
    expect(kindOfTool('get_e2e_history')).toBe('e2e_history')
    for (const [kind, data] of Object.entries(payloads))
      expect(resolveResult(kind, normalizeResult(kind, data)).status, kind).toBe('ok')
  })

  it('take a test that has no time, as a spec file that never ran', () => {
    const untimed = { ...testRow, duration_ms: null }
    const never = { ...stat, p50_ms: null, p95_ms: null }
    const results = [{ ...past, duration_ms: null }]
    const bare = {
      e2e_run: { ...run, runs: [{ ...run.runs[0], tests: [untimed] }] },
      e2e_test: { ...test, test: untimed },
      e2e_history: { ...history, test: never, results, first_failing: results[0], projects: [never] },
    }
    for (const [kind, data] of Object.entries(bare))
      expect(resolveResult(kind, normalizeResult(kind, data)).status, kind).toBe('ok')
  })

  it('fall back on a payload of the wrong shape instead of drawing half of it', () => {
    expect(isE2ERunsResult({ ...runs, runs: [{ repo: 'o/r' }] })).toBe(false)
    expect(isE2ERunResult({ ...run, runs: [{ ...run.runs[0], totals: {} }] })).toBe(false)
    expect(isE2ETestResult({ ...test, attempts: [{ retry: 0, status: 'exploded' }] })).toBe(false)
    expect(isE2EHistoryResult({ ...history, first_failing: {} })).toBe(false)
  })
})

describe('E2ERunsView', () => {
  const data = normalizeResult('e2e_runs', runs)
  const out = isE2ERunsResult(data) ? html(<E2ERunsView data={data} />) : ''

  it('links each run to its tests and says how many were left out', () => {
    expect(out).toContain('/run/o/r/55/1?tab=tests&amp;tool=playwright')
    expect(out).toContain('Showing 1 of 9 runs.')
  })

  it('never turns an unknown rate into zero', () => {
    expect(out).toContain('not available')
    expect(out).not.toContain('>0%<')
  })
})

describe('E2ERunView', () => {
  const data = normalizeResult('e2e_run', run)
  const out = isE2ERunResult(data) ? html(<E2ERunView data={data} />) : ''

  it('warns about a shard without a report and links each test to its evidence', () => {
    expect(out).toContain('Shard 3 of 3 left no report')
    expect(out).toContain(`test=${'a'.repeat(32)}`)
    expect(out).toContain('Showing 1 of 30 tests.')
    expect(out).toContain('New')
  })

  it('writes the title of a test as text', () => {
    expect(out).toContain('pays &lt;img src=x&gt;')
    expect(out).not.toContain('<img')
  })

  it('tells the results of an earlier attempt of the run from those of this one', () => {
    const carried = [{ from_attempt: 1, shards: [1], specs: 1, tests: 1 }]
    const rerun = normalizeResult('e2e_run', {
      ...run,
      runs: [{ ...run.runs[0], carried, tests: [{ ...testRow, from_attempt: 1 }] }],
    })
    const drawn = isE2ERunResult(rerun) ? html(<E2ERunView data={rerun} />) : ''
    expect(drawn).toContain('1 of 3 tests is from attempt 1 of this run, with all of shard 1.')
    expect(drawn).toContain('From attempt 1')
    expect(out).not.toMatch(/from attempt/i)
  })

  it('says so when the run has no browser tests', () => {
    const none: E2ERunResult = { repo: 'o/r', run_id: 1, run_attempt: 1, runs: [] }
    expect(html(<E2ERunView data={none} />)).toContain('No browser tests in this run')
  })
})

describe('E2ETestView', () => {
  const data = normalizeResult('e2e_test', test)
  const out = isE2ETestResult(data) ? html(<E2ETestView data={data} />) : ''

  it('shows the error of each attempt with its colours as classes, the steps and what was kept', () => {
    expect(out).toContain('class="term-danger"')
    expect(out).toContain('FAILED Pay')
    expect(out).toContain('Kept: 1 image, 1 video.')
  })
})

describe('E2EHistoryView', () => {
  const data = normalizeResult('e2e_history', history)
  const out = isE2EHistoryResult(data) ? html(<E2EHistoryView data={data} />) : ''

  it('names the first failing commit and links each result to its run', () => {
    expect(out).toContain('fe5dbbc')
    expect(out).toContain('/run/o/r/54/1?tab=tests')
    expect(out).toContain('7 of 20 runs')
  })

  it('says that a retry count no report could tell is not available', () => {
    expect(out).toContain('not available')
  })

  it('draws no height and no median for results nothing timed', () => {
    const untimed = { ...past, duration_ms: null }
    const none = normalizeResult('e2e_history', {
      ...history,
      test: { ...stat, p50_ms: null },
      results: [untimed],
      first_failing: untimed,
    })
    const strip = isE2EHistoryResult(none) ? html(<E2EHistoryView data={none} />) : ''
    expect(strip).toContain('None has a duration.')
    expect(strip).toContain('is-timeless')
    expect(strip).not.toContain('is-median')
    expect(out).not.toContain('is-timeless')
    expect(out).toContain('>7.4s<')
    expect(out).toContain('is-median')
  })
})
