import { describe, expect, it } from 'vite-plus/test'
import {
  causesOf,
  count,
  coverageText,
  facet,
  failureStep,
  idleMs,
  isFiltered,
  lanesOf,
  matches,
  missingText,
  ms,
  notableText,
  share,
  slowest,
  spanKey,
  specRows,
  splitMedia,
  suiteOf,
  titleOf,
  toolOf,
  totalsText,
  verdict,
  viewOf,
  whyUnavailable,
  worstTests,
} from './derive'
import { e2eRun, e2eTest, media, totals } from './testData'
import type { E2ESpec, FailureGroup, Lane, Span } from './types'

const group = (id: string, tests: string[]): FailureGroup => ({ id, message: `cause ${id}`, count: 1, tests })

const note = (reason: string, over: { artifact?: string; shard?: number; count?: number } = {}) => ({
  reason,
  artifact: '',
  shard: 0,
  count: 0,
  ...over,
})

describe('figures the report cannot tell', () => {
  it('are named as not available and never shown as zero', () => {
    expect(ms(null)).toBe('not available')
    expect(share(null)).toBe('not available')
    expect(count(null)).toBe('not available')
  })

  it('stay apart from a real zero', () => {
    expect(ms(0)).toBe('0ms')
    expect(share(0)).toBe('0%')
    expect(count(0)).toBe('0')
  })
})

describe('ms', () => {
  it('reads as milliseconds, then seconds with one digit, then the usual duration', () => {
    expect(ms(820)).toBe('820ms')
    expect(ms(4210)).toBe('4.2s')
    expect(ms(22_000)).toBe('22s')
    expect(ms(125_000)).toBe('2m 05s')
  })
})

describe('the name of a test', () => {
  it('is the last part of its title, with the suites before it', () => {
    const t = { title_path: ['Checkout', 'Card', 'pays'] }
    expect(titleOf(t)).toBe('pays')
    expect(suiteOf(t)).toBe('Checkout › Card')
  })

  it('has words of its own when the report gave no title', () => {
    expect(titleOf({ title_path: [] })).toBe('Untitled test')
  })
})

describe('verdict', () => {
  it('is the worst result that asks for attention', () => {
    expect(verdict(totals({ failed: 1, flaky: 2, passed: 9 }))).toBe('failed')
    expect(verdict(totals({ flaky: 1, passed: 9 }))).toBe('flaky')
    expect(verdict(totals({ passed: 9, skipped: 3, not_run: 1 }))).toBe('passed')
  })

  it('says not run or skipped only when nothing ran', () => {
    expect(verdict(totals({ not_run: 2, skipped: 1 }))).toBe('not_run')
    expect(verdict(totals({ skipped: 1 }))).toBe('skipped')
    expect(verdict(totals({ skipped: 1, flaky: null, not_run: null }))).toBe('skipped')
  })
})

describe('the words for totals', () => {
  it('list every count that is not zero, worst first', () => {
    expect(totalsText(totals({ passed: 9, failed: 2, flaky: 1, skipped: 1, not_run: 1 }))).toBe(
      '2 failed, 1 flaky, 1 not run, 1 skipped, 9 passed',
    )
    expect(totalsText(totals())).toBe('no test')
  })

  it('keep only what needs attention, or how many passed', () => {
    expect(notableText(totals({ passed: 9, failed: 2, skipped: 1 }))).toBe('2 failed')
    expect(notableText(totals({ passed: 9, skipped: 1 }))).toBe('9 passed, 1 skipped')
  })
})

describe('viewOf', () => {
  it('opens on the causes when a test failed and on the specs when none did', () => {
    expect(viewOf(e2eRun({ totals: totals({ failed: 1 }) }), undefined)).toBe('causes')
    expect(viewOf(e2eRun({ totals: totals({ flaky: 1 }) }), undefined)).toBe('specs')
  })

  it('gives way to the view the address asks for', () => {
    expect(viewOf(e2eRun({ totals: totals({ failed: 1 }) }), 'timeline')).toBe('timeline')
  })
})

describe('toolOf', () => {
  const runs = [
    e2eRun({ framework: 'cypress', tests: [e2eTest({ id: 'c' })] }),
    e2eRun({ framework: 'playwright', tests: [e2eTest({ id: 'p' })] }),
  ]

  it('is the tool that ran the linked test when the address names none', () => {
    expect(toolOf(runs, { test: 'p' })).toBe('playwright')
    expect(toolOf(runs, { test: 'c' })).toBe('cypress')
  })

  it('gives way to the tool the address names', () => {
    expect(toolOf(runs, { tool: 'cypress', test: 'p' })).toBe('cypress')
  })

  it('leaves the choice to the page without a test, or with one the run does not have', () => {
    expect(toolOf(runs, {})).toBeUndefined()
    expect(toolOf(runs, { test: 'gone' })).toBeUndefined()
  })
})

describe('matches', () => {
  const t = e2eTest({ outcome: 'failed', tags: ['@smoke', '@pay'], title_path: ['Checkout', 'Pays by card'] })

  it('keeps every test without a filter', () => {
    expect(matches(t, {})).toBe(true)
    expect(isFiltered({ outcome: [], q: '' })).toBe(false)
  })

  it('needs one value of each filter that is set', () => {
    expect(matches(t, { outcome: ['failed', 'flaky'], project: ['chromium'], tag: ['@pay'] })).toBe(true)
    expect(matches(t, { outcome: ['failed'], project: ['webkit'] })).toBe(false)
    expect(matches(t, { tag: ['@slow'] })).toBe(false)
    expect(isFiltered({ tag: ['@slow'] })).toBe(true)
  })

  it('searches the whole title and the spec file without case', () => {
    expect(matches(t, { q: ' CHECKOUT pays ' })).toBe(true)
    expect(matches(t, { q: 'cart.spec' })).toBe(true)
    expect(matches(t, { q: 'refund' })).toBe(false)
  })
})

describe('worstTests', () => {
  it('puts failures first, then flaky, not run, skipped and passed, the slowest first in each', () => {
    const tests = [
      e2eTest({ id: 'p', outcome: 'passed' }),
      e2eTest({ id: 's', outcome: 'skipped' }),
      e2eTest({ id: 'n', outcome: 'not_run' }),
      e2eTest({ id: 'k', outcome: 'flaky' }),
      e2eTest({ id: 'f', outcome: 'failed', duration_ms: 10 }),
      e2eTest({ id: 'F', outcome: 'failed', duration_ms: 20 }),
    ]
    expect(worstTests(tests).map((t) => t.id)).toEqual(['F', 'f', 'k', 'n', 's', 'p'])
  })
})

describe('causesOf', () => {
  const tests = [
    e2eTest({ id: 'old', outcome: 'failed', failure: 'known' }),
    e2eTest({ id: 'old2', outcome: 'failed', failure: 'known' }),
    e2eTest({ id: 'fresh', outcome: 'failed', failure: 'new' }),
    e2eTest({ id: 'retry', outcome: 'flaky' }),
    e2eTest({ id: 'ok' }),
  ]

  it('puts a new cause before a known one, however many tests it broke, and flaky ones last', () => {
    const causes = causesOf(
      [group('R', ['retry']), group('K', ['old', 'old2']), group('N', ['fresh'])],
      tests,
    )
    expect(causes.map((c) => [c.id, c.age, c.tests.length])).toEqual([
      ['N', 'new', 1],
      ['K', 'known', 2],
      ['R', null, 1],
    ])
  })

  it('keeps a failed test that no cause covers, in a group of its own at the end', () => {
    const causes = causesOf([group('N', ['fresh'])], tests)
    expect(causes.at(-1)).toMatchObject({ id: '', age: 'known' })
    expect(causes.at(-1)?.tests.map((t) => t.id)).toEqual(['old', 'old2'])
  })

  it('leaves out a cause whose tests are filtered away or unknown', () => {
    expect(causesOf([group('X', ['gone'])], [e2eTest({ id: 'ok' })])).toEqual([])
  })
})

const spec = (over: Partial<E2ESpec>): E2ESpec => ({
  path: 'a.spec.ts',
  project: 'chromium',
  shards: [],
  duration_ms: 10,
  totals: totals({ tests: 2, passed: 2 }),
  ...over,
})

describe('specRows', () => {
  it('adds up one file over its projects, worst first', () => {
    const rows = specRows(
      [
        spec({}),
        spec({ project: 'firefox', totals: totals({ tests: 2, passed: 1, flaky: 1 }) }),
        spec({ path: 'b.spec.ts', totals: totals({ tests: 1, failed: 1 }) }),
      ],
      {},
    )
    expect(rows.map((r) => r.path)).toEqual(['b.spec.ts', 'a.spec.ts'])
    expect(rows[1]).toMatchObject({
      projects: ['chromium', 'firefox'],
      duration_ms: 20,
      totals: { tests: 4, passed: 3, flaky: 1 },
    })
  })

  it('keeps a count unknown when one project cannot tell it', () => {
    const rows = specRows(
      [spec({}), spec({ project: 'x', totals: totals({ flaky: null, not_run: null }) })],
      {},
    )
    expect(rows[0]?.totals).toMatchObject({ flaky: null, not_run: null })
  })

  it('follows the project and the spec filter', () => {
    const all = [spec({}), spec({ project: 'firefox' }), spec({ path: 'b.spec.ts' })]
    expect(specRows(all, { project: ['firefox'] })).toHaveLength(1)
    expect(specRows(all, { spec: ['b.spec.ts'] }).map((r) => r.path)).toEqual(['b.spec.ts'])
  })
})

describe('failureStep', () => {
  const tests = ['f1', 'f2', 'f3']
    .map((id) => e2eTest({ id, outcome: 'failed' as const }))
    .concat(e2eTest({ id: 'ok' }))
  const groups = [group('A', ['f1', 'f2']), group('B', ['f3'])]

  it('steps through the failed tests in the order the causes list them', () => {
    expect(failureStep(tests, groups, 'f2')).toEqual({ at: 2, total: 3, prev: 'f1', next: 'f3' })
    expect(failureStep(tests, groups, 'f1')).toMatchObject({ prev: null, next: 'f2' })
    expect(failureStep(tests, groups, 'f3')).toMatchObject({ prev: 'f2', next: null })
  })

  it('leads from a test that passed to the first failure', () => {
    expect(failureStep(tests, groups, 'ok')).toEqual({ at: 0, total: 3, prev: null, next: 'f1' })
  })

  it('counts a test once when two causes list it', () => {
    expect(failureStep(tests, [...groups, group('C', ['f1'])], 'f1').total).toBe(3)
  })
})

describe('splitMedia', () => {
  it('joins the three images of one check, and tells what to look at from what to download', () => {
    const split = splitMedia([
      media({ id: 'e', group: 'home', role: 'expected' }),
      media({ id: 'd', group: 'home', role: 'diff' }),
      media({ id: 'a', group: 'home', role: 'actual' }),
      media({ id: 's' }),
      media({ id: 'v', kind: 'video' }),
      media({ id: 't', kind: 'trace' }),
      media({ id: 'o', kind: 'other' }),
    ])
    expect(split.comparisons).toHaveLength(1)
    expect(split.comparisons[0]).toMatchObject({
      id: 'home',
      expected: { id: 'e' },
      actual: { id: 'a' },
      diff: { id: 'd' },
    })
    expect(split.views.map((m) => m.id)).toEqual(['s', 'v'])
    expect(split.files.map((m) => m.id)).toEqual(['t', 'o'])
  })

  it('leaves the place of an image the report lacks empty', () => {
    expect(splitMedia([media({ group: 'x', role: 'actual' })]).comparisons[0]).toMatchObject({
      expected: null,
      diff: null,
    })
  })
})

describe('what was left out of a report', () => {
  it('is said in words, with the artifact when it is known', () => {
    expect(coverageText(note('too_large', { artifact: 'videos' }))).toBe(
      'videos is over the size limit and was not read.',
    )
    expect(coverageText(note('expired'))).toMatch(/^An artifact expired/)
    expect(coverageText(note('truncated', { count: 40 }))).toContain('40 more')
  })

  it('passes over a missing shard, which has a note of its own, and a reason it does not know', () => {
    expect(coverageText(note('missing_shard', { shard: 3 }))).toBeNull()
    expect(coverageText(note('brand_new_reason'))).toBeNull()
    expect(coverageText(note('constructor'))).toBeNull()
  })

  it('names the shards without a report', () => {
    expect(missingText({ total: 3, reported: [1, 2], missing: [3] })).toBe(
      'Shard 3 of 3 left no report, so the totals are partial.',
    )
    expect(missingText({ total: 4, reported: [1], missing: [2, 3, 4] })).toMatch(/^Shards 2, 3, 4 of 4 left/)
    expect(missingText({ total: 2, reported: [1, 2], missing: [] })).toBeNull()
    expect(missingText(null)).toBeNull()
  })

  it('tells a shard no machine reported from one that only a part of a matrix reported', () => {
    expect(missingText({ total: 3, reported: [1, 3], missing: [2, 3] })).toBe(
      'Shard 2 of 3 left no report. Shard 3 of 3 left a report on some machines only, so the totals are partial.',
    )
  })

  it('says why a file cannot be shown, also for a reason it does not know', () => {
    expect(whyUnavailable(media({ available: false, reason: 'expired' }))).toMatch(/deleted this artifact/)
    expect(whyUnavailable(media({ available: false, reason: '__proto__' }))).toBe(
      'This file cannot be shown.',
    )
  })
})

const span = (over: Partial<Span>): Span => ({
  test: 'a',
  spec: 's',
  project: 'p',
  title: 't',
  retry: 0,
  status: 'passed',
  offset_ms: 0,
  duration_ms: 10,
  ...over,
})
const lane = (busy_ms: number, spans: Span[]): Lane => ({
  id: 'l',
  framework: 'playwright',
  label: 'L',
  shard: 0,
  job_id: 0,
  busy_ms,
  spans,
})

describe('the timeline of a run', () => {
  it('counts as idle what a lane did not work of the whole run', () => {
    expect(idleMs(lane(300, []), 1000)).toBe(700)
    expect(idleMs(lane(1200, []), 1000)).toBe(0)
  })

  it('ranks the slowest bars over all lanes and tells the attempts of one test apart', () => {
    const long = span({ test: 'b', duration_ms: 90 })
    const again = span({ retry: 1, offset_ms: 20, duration_ms: 50 })
    const ranks = slowest([lane(0, [span({}), again]), lane(0, [long])], 2)
    expect(ranks.get(spanKey(long))).toBe(1)
    expect(ranks.get(spanKey(again))).toBe(2)
    expect(ranks.get(spanKey(span({})))).toBeUndefined()
  })

  it('draws the lanes of the tool on screen only, from its first bar to its last', () => {
    const cypress: Lane = {
      ...lane(40, [span({ offset_ms: 700, duration_ms: 10 }), span({ offset_ms: 900, duration_ms: 30 })]),
      framework: 'cypress',
    }
    const both = { lanes: [lane(10, [span({})]), cypress], duration_ms: 1000 }
    expect(lanesOf(both, 'cypress')).toEqual({ lanes: [cypress], axis: { from: 700, total: 230 } })
    const alone = { lanes: [cypress], duration_ms: 1000 }
    expect(lanesOf(alone, 'cypress').axis).toEqual({ from: 0, total: 1000 })
    expect(lanesOf(alone, 'playwright')).toEqual({ lanes: [], axis: { from: 0, total: 0 } })
  })
})

describe('facet', () => {
  it('orders the values by use, then by name, and drops the empty one', () => {
    expect(facet(['b', 'a', '', 'c', 'c'])).toEqual(['c', 'a', 'b'])
  })
})
