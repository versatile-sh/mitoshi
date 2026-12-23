import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { rankOf } from './heads.fixture'
import { NameHead, RunRows, SpecStatRows, SuiteRows, TestStatRows, type HeadNote } from './StatRows'
import { runRow as row, testStat, totals } from './testData'
import type { SpecStat, SuiteStat, TestStat } from './types'

const head = (note: HeadNote): string => renderToStaticMarkup(<NameHead note={note}>Run</NameHead>)

describe('the rows of runs with tests', () => {
  it('tell the two tools of one workflow run apart', () => {
    const out = renderToStaticMarkup(
      <RunRows runs={[row({ framework: 'cypress' }), row({ framework: 'playwright' })]} fleet />,
    )
    const cells = [...out.matchAll(/data-label="Stack"[^>]*><span[^>]*>([^<]+)</g)].map((m) => m[1])
    expect(cells).toEqual(['Cypress', 'Playwright'])
    expect(out).toContain('Cypress\u00a0· 5 passed\u00a0· main')
  })

  it('say how many tests keep the result of an earlier attempt of the run', () => {
    const out = renderToStaticMarkup(
      <RunRows runs={[row({ run_attempt: 2, totals: totals({ tests: 2, passed: 2 }), carried: 3 })]} fleet />,
    )
    expect(out).toContain('Playwright\u00a0· 2 passed, 3 from before\u00a0· main')
    expect(out).toContain('title="2 passed, 3 from an earlier attempt"')
  })
})

const one = (tab: 'tests' | 'flaky', over: Partial<TestStat>): string =>
  renderToStaticMarkup(<TestStatRows tests={[testStat(over)]} tab={tab} fleet to={() => '/x'} />)

describe('the rows of tests over the time range', () => {
  const tests = [testStat({ failed: 4, failure_rate: 0.1 }), testStat({ id: 'b', title_path: ['pays'] })]

  const draw = (tab: 'tests' | 'flaky' | 'slowest', open = ''): string =>
    renderToStaticMarkup(
      <TestStatRows
        tests={tests}
        tab={tab}
        fleet
        to={(t) => `/tests?open=${t.id}`}
        open={open}
        note={{ count: '20 in 83 runs' }}
      />,
    )

  it('open where the list says, each with its chevron, and mark the one on screen', () => {
    const out = draw('tests', 'o/r/b')
    expect([...out.matchAll(/href="(\/tests\?open=[^"]+)"/g)].map((m) => m[1])).toEqual([
      '/tests?open=a',
      '/tests?open=b',
    ])
    expect(out.match(/e2e-row-go/g)).toHaveLength(2)
    expect(out.slice(out.indexOf('<tr class="is-open"'))).toContain('/tests?open=b')
    expect(draw('tests')).not.toContain('is-open"')
  })

  it('say how many there are in the head of the names, and end with the figure that orders them', () => {
    expect(draw('tests')).toContain('20 in 83 runs')
    expect(rankOf(draw('tests'))).toBe('Failed')
    expect(rankOf(draw('flaky'))).toBe('Flaky')
    expect(rankOf(draw('slowest'))).toBe('Slowest 5%')
  })

  it('say how many rows there are, and mark that the note has more to say about them', () => {
    const more = ['3 with a missing shard', '44 with a limited report']
    const out = head({ count: '83 runs', more, about: 'The runs, newest first.' })
    expect(out).toContain('<span class="e2e-head-count">83 runs</span><svg')
    expect(out).toContain('The runs, newest first. 3 with a missing shard, 44 with a limited report.')
    expect(head({ count: '83 runs', more: [] })).not.toContain('<svg')
  })

  it('count the runs a test failed in, as they are ordered by it, without the ones that left it out', () => {
    const out = one('tests', { runs: 20, skipped: 3, failed: 8 })
    expect(out).toContain('>8 of 17<')
    expect(out).toContain('share-track')
  })

  it('draw no empty bar for a test that never failed', () => {
    const out = one('tests', { runs: 17, failed: 0 })
    expect(out).toContain('>0 of 17<')
    expect(out).not.toContain('share-track')
  })

  it('count both signs of a flaky test in one figure and name each of them', () => {
    const out = one('flaky', { runs: 20, flaky: 4, mixed_commits: 1, severity: 'often' })
    expect(out).toContain('5 of 20')
    expect(out).toContain('Often: 4 runs where it passed on a retry, 1 commit that both failed and passed it')
  })
})

describe('the rows of suites and of files', () => {
  const {
    repo,
    framework,
    runs,
    failed,
    flaky,
    failure_rate,
    flaky_rate,
    p50_ms,
    p95_ms,
    last_outcome,
    last_at,
  } = testStat({ failed: 4, failure_rate: 0.1 })
  const stat = {
    repo,
    framework,
    runs,
    failed,
    flaky,
    failure_rate,
    flaky_rate,
    p50_ms,
    p95_ms,
    last_outcome,
    last_at,
  }
  const suite: SuiteStat = { ...stat, tests: 26, last_run_id: 128, last_run_attempt: 1 }
  const spec: SpecStat = { ...stat, path: 'tests/cart.spec.ts', projects: ['chromium'], tests: 5 }

  it('end with the figure that orders them', () => {
    expect(rankOf(renderToStaticMarkup(<SuiteRows suites={[suite]} fleet to={() => '/tests'} />))).toBe(
      'Failing',
    )
    expect(rankOf(renderToStaticMarkup(<SpecStatRows specs={[spec]} fleet />))).toBe('Slowest 5%')
  })
})
