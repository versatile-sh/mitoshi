import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { E2ERunView } from './e2eViews'
import { isE2ERunResult } from './guards'
import { normalizeResult } from './normalize'

vi.stubGlobal('location', { hash: '', search: '' })

const none = { tests: 0, passed: 0, failed: 0, flaky: 0, skipped: 0, not_run: 0 }

const suite = {
  job_id: 7,
  runner: 'playwright',
  shard: 2,
  shards: 3,
  state: 'running',
  silent_s: 1,
  specs: { done: 4, total: 9, failed: 1, not_run: 1, running: 2 },
  tests: { ...none, tests: 12, passed: 9, failed: 2, flaky: 1 },
  untrusted: { running: 'e2e/pay.spec.ts, e2e/cart.spec.ts' },
}

const failed = {
  job_id: 7,
  outcome: 'failed',
  duration_ms: 7400,
  retries: 2,
  at: '2026-12-21T10:00:00Z',
  untrusted: { spec: 'e2e/login.spec.ts', project: 'chromium', title: 'Login › opens <img src=x>' },
}

const live = { suites: [suite], tests: [failed], truncated: false }

const run = {
  repo: 'o/r',
  run_id: 55,
  run_attempt: 1,
  runs: [],
  coverage: [],
  notice: 'n',
  in_progress: true,
  live,
}

const accepts = (payload: unknown): boolean => isE2ERunResult(normalizeResult('e2e_run', payload))

const html = (payload: unknown): string => {
  const data = normalizeResult('e2e_run', payload)
  return isE2ERunResult(data) ? renderToStaticMarkup(<E2ERunView data={data} />) : 'refused'
}

const machine = (over: object): string => html({ ...run, live: { ...live, suites: [{ ...suite, ...over }] } })

describe('E2ERunView of a run that still goes', () => {
  it('draws each machine with its specs, its failures and what it runs', () => {
    const out = html(run)
    expect(out).toContain('Browser tests so far')
    expect(out).toContain('Shard 2 of 3')
    expect(out).toContain('#/run/o/r/55/1?tab=jobs&amp;job=7&amp;pane=tests')
    expect(out).toContain('3 of 9 specs')
    expect(out).toContain('Runs e2e/pay.spec.ts, e2e/cart.spec.ts')
    expect(out).toContain('2 failed')
    expect(out).toContain('1 flaky')
    expect(out).toContain('1 not run')
  })

  it('lists the failed tests, with the text of CI as text', () => {
    const out = html(run)
    expect(out).toContain('opens &lt;img src=x&gt;')
    expect(out).toContain('e2e/login.spec.ts · chromium')
    expect(out).toContain('7.4s')
    expect(out).not.toContain('<img')
  })

  it.each([
    ['no_result_yet', 'No result yet, they may come all at once'],
    ['between_specs', 'Waiting for the next spec'],
    ['silent', 'Its sampler went silent'],
    ['ended', 'Suite ended, waiting for its report'],
    ['reported', 'Its report is here'],
  ])('says why a machine in the state %s shows no spec', (state, text) => {
    expect(machine({ state, untrusted: {} })).toContain(text)
  })

  it('does not wait for a next spec when every one ended', () => {
    const specs = { done: 9, total: 9, failed: 0, not_run: 0, running: 0 }
    expect(machine({ state: 'between_specs', specs })).toContain('Every spec of it ended')
  })

  it('counts the specs alone when their total is not known', () => {
    const out = machine({ specs: { ...suite.specs, total: null }, shard: undefined, shards: undefined })
    expect(out).toContain('3 specs')
    expect(out).toContain('Job 7')
  })

  it('names a spec file that failed as a whole', () => {
    const whole = {
      ...failed,
      whole_spec: true,
      duration_ms: null,
      untrusted: { ...failed.untrusted, title: '' },
    }
    const out = html({ ...run, live: { ...live, tests: [whole] } })
    expect(out).toContain('The file failed as a whole')
    expect(out).toContain('e2e/login.spec.ts')
  })

  it('tells what it leaves out', () => {
    const out = html({ ...run, live: { ...live, suites_more: 2, truncated: true } })
    expect(out).toContain('2 more machines not listed.')
    expect(out).toContain('More failed or flaky tests are not listed.')
    expect(html(run)).not.toContain('not listed')
  })

  it('keeps a shard without a report as one that may still send it', () => {
    const tool = {
      framework: 'playwright',
      limited: false,
      duration_ms: 1000,
      totals: { ...none, tests: 1, passed: 1 },
      shards: { total: 3, reported: [1], missing: [2, 3] },
      tests: [],
      matched: 0,
    }
    expect(html({ ...run, runs: [tool] })).toContain('Shards 2, 3 of 3 sent no report yet')
    expect(html({ ...run, runs: [tool] })).toContain('Every test so far passed or was skipped.')
    expect(html({ ...run, runs: [tool], in_progress: false, live: undefined })).toContain('left no report')
  })
})

describe('E2ERunView of a run without a report', () => {
  it('says that a run which goes has no result so far', () => {
    expect(html({ ...run, live: undefined })).toContain('No browser test result so far')
    expect(html({ ...run, live: undefined, in_progress: false })).toContain('No browser tests in this run')
  })

  it('keeps what came live as the past of a run that ended', () => {
    const over = { ...run, in_progress: false }
    expect(html(over)).toContain('Browser tests while it ran')
    expect(html(over)).toContain('The job ended before its suite did')
    expect(html(over)).not.toContain('so far')
    const ended = { ...over, live: { ...live, suites: [{ ...suite, state: 'ended' }] } }
    expect(html(ended)).toContain('Suite ended and left no report')
  })
})

describe('isE2ERunResult', () => {
  it('takes the payload of a server without live results', () => {
    expect(accepts({ ...run, live: undefined, in_progress: undefined })).toBe(true)
    expect(accepts({ ...run, live: { ...live, tests: null } })).toBe(true)
  })

  it('refuses live results of the wrong shape', () => {
    for (const bad of [
      { ...live, suites: [{}] },
      { ...live, suites: [{ ...suite, state: 'melted' }] },
      { ...live, suites: [{ ...suite, tests: {} }] },
      { ...live, tests: [{ outcome: 'failed' }] },
      { suites: [suite], tests: [] },
    ])
      expect(accepts({ ...run, live: bad })).toBe(false)
  })
})
