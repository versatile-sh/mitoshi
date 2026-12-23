import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { isE2EComparisonResult } from './comparisonGuard'
import { E2EComparisonView } from './comparisonView'
import { normalizeResult } from './normalize'
import { kindOfTool, resolveResult } from './registry'

vi.stubGlobal('location', { pathname: '/', search: '' })

const html = (node: ReactNode): string => renderToStaticMarkup(node)

const totals = { tests: 26, passed: 21, failed: 2, flaky: 1, skipped: 1, not_run: 1 }

const row = (list: string, title: string, extra: object = {}) => ({
  list,
  id: title.padEnd(32, '0'),
  outcome: 'failed',
  base_outcome: 'passed',
  duration_ms: 7000,
  base_duration_ms: 6000,
  untrusted: { spec: 'tests/pay.spec.ts', project: 'chromium', title: `Checkout › ${title}` },
  ...extra,
})

const none = { count: 0 }

const tool = {
  framework: 'playwright',
  base: {
    run_id: 90,
    run_attempt: 1,
    run_number: 1116,
    sha: 'abc',
    at: '2026-12-20T10:00:00Z',
    duration_ms: 34_000,
    totals,
    gaps: [],
  },
  gaps: [],
  duration_ms: 35_000,
  totals,
  failed: { new: { count: 1 }, known: none, unknown: none, fixed: { count: 3 } },
  flaky: { new: none, known: none, unknown: none, gone: none },
  added: none,
  removed: { count: 1 },
  changed: { count: 6 },
  tests: [
    row('failed.new', 'pays <img src=x>', { failure: 'new' }),
    row('failed.fixed', 'refunds', { outcome: 'passed', base_outcome: 'failed' }),
    row('removed', 'ships', { outcome: undefined }),
  ],
  matched: 5,
  truncated: true,
}

const run = {
  run_id: 71,
  run_attempt: 1,
  run_number: 1117,
  running: false,
  pull_request: 712,
  tools: [tool],
  coverage: [],
  untrusted: { workflow: 'ci', base_branch: 'main' },
}

const result = {
  repo: 'o/r',
  number: 712,
  sha: 'abc',
  runs: [run],
  reading: 0,
  looking: 0,
  not_read: 0,
  notice: 'n',
}

const draw = (payload: unknown): string => {
  const data = normalizeResult('e2e_comparison', payload)
  return isE2EComparisonResult(data) ? html(<E2EComparisonView data={data} />) : 'refused'
}

const only = (extra: object) => draw({ ...result, runs: [{ ...run, tools: [{ ...tool, ...extra }] }] })

describe('the result of the comparison tool', () => {
  it('maps to a kind that takes it', () => {
    const kind = kindOfTool('get_e2e_comparison')
    expect(kind).toBe('e2e_comparison')
    expect(resolveResult('e2e_comparison', normalizeResult('e2e_comparison', result)).status).toBe('ok')
  })

  it('puts each test in its list, links it to the comparison of the run and names the base', () => {
    const out = draw(result)
    expect(out).toContain('New failures')
    expect(out).toContain('main #1116')
    expect(out).toContain('Playwright tests of ci')
    expect(out).toMatch(/\/run\/o\/r\/71\/1\?[^"]*view=compare[^"]*test=pays/)
    expect(out).toContain('Showing 3 of 5 tests.')
    expect(out).toContain('pays &lt;img src=x&gt;')
  })

  it('opens a test that is gone in the base run', () => {
    expect(draw(result)).toMatch(/\/run\/o\/r\/90\/1\?[^"]*test=ships/)
  })

  it('says what is missing of a tool without a report and never counts it as zero', () => {
    const out = only({
      totals: null,
      gaps: ['no_report'],
      failed: { new: null, known: null, unknown: null, fixed: null },
      flaky: { new: null, known: null, unknown: null, gone: null },
      added: null,
      removed: null,
      changed: null,
      tests: [],
      matched: 0,
    })
    expect(out).toContain('Playwright left no report in this run, and a job failed.')
    expect(out).not.toContain('26 → 0')
  })

  it('claims no difference only when every list is empty', () => {
    const calm = {
      failed: { new: none, known: none, unknown: none, fixed: none },
      removed: none,
      tests: [],
      matched: 0,
    }
    expect(only({ ...calm, changed: { count: 6 } })).toContain('No difference')
    expect(only({ tests: [], matched: 0 })).toContain('The list that was asked for is empty.')
  })

  it('tells a run without a report and runs that were still being read', () => {
    const bare = { ...run, tools: [] }
    expect(draw({ ...result, runs: [bare] })).toContain('ci: no browser test report.')
    expect(draw({ ...result, runs: [{ ...bare, running: true }] })).toContain('ci: still going')
    expect(draw({ ...result, runs: [], reading: 1, looking: 1 })).toContain('2 more runs')
    expect(draw({ repo: 'o/r', runs: [] })).toContain('No browser tests to compare')
  })

  it('falls back on a payload of the wrong shape instead of drawing half of it', () => {
    expect(only({ failed: {} })).toBe('refused')
    expect(only({ tests: [{ list: 'failed.new' }] })).toBe('refused')
    expect(only({ base: {} })).toBe('refused')
    expect(draw({ ...result, runs: [{ ...run, tools: undefined }] })).toBe('refused')
  })
})
