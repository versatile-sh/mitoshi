import { describe, expect, it } from 'vite-plus/test'
import contract from '../../../../docs/CONTRACT.md?raw'
import {
  balanceText,
  carriedText,
  causesOf,
  count,
  coverageText,
  facet,
  failureStep,
  globOf,
  globsText,
  idleMs,
  isFiltered,
  keptText,
  laneName,
  lanesOf,
  machinesOf,
  matches,
  missingText,
  ms,
  notableText,
  notesFor,
  notesText,
  fileOf,
  placeOf,
  share,
  slowest,
  spanKey,
  notRunText,
  specRows,
  specVerdict,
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
import type { Carried, CoverageNote, E2ESpec, FailureGroup, Lane, Span } from './types'

const group = (id: string, tests: string[], framework = 'playwright'): FailureGroup => ({
  id,
  message: `cause ${id}`,
  others: {},
  count: 1,
  tests,
  framework,
})

const note = (reason: string, over: Partial<CoverageNote> = {}): CoverageNote => ({
  reason,
  artifact: '',
  framework: null,
  shard: 0,
  count: 0,
  names: [],
  patterns: [],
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
    expect(placeOf({ ...t, spec: 'a.cy.js', project: 'electron' })).toEqual([
      'Checkout › Card',
      'a.cy.js',
      'electron',
    ])
    expect(placeOf({ title_path: ['a.cy.js'], spec: 'a.cy.js', project: 'electron' })).toEqual(['electron'])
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

  it('is the tool that ran the linked test when the address names none, or all of them when there are several', () => {
    expect(toolOf(runs.slice(1), { test: 'p' })).toBe('playwright')
    expect(toolOf(runs, { test: 'c' })).toBe('all')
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
      e2eTest({ id: 'untimed', outcome: 'failed', duration_ms: null }),
      e2eTest({ id: 'f', outcome: 'failed', duration_ms: 10 }),
      e2eTest({ id: 'F', outcome: 'failed', duration_ms: 20 }),
    ]
    expect(worstTests(tests).map((t) => t.id)).toEqual(['F', 'f', 'untimed', 'k', 'n', 's', 'p'])
  })

  it('puts a new failure before a slower known one, and one in quarantine last', () => {
    const quarantine = {
      repo: 'o/r',
      suite: 'a',
      name: 'a',
      actor: 'ana',
      at: '2026-11-28T10:00:00Z',
      expired: false,
    }
    const tests = [
      e2eTest({ id: 'aside', outcome: 'failed', duration_ms: 90, quarantine }),
      e2eTest({ id: 'known', outcome: 'failed', duration_ms: 80, failure: 'known' }),
      e2eTest({ id: 'unknown', outcome: 'failed', duration_ms: 70 }),
      e2eTest({ id: 'new', outcome: 'failed', duration_ms: 10, failure: 'new' }),
    ]
    expect(worstTests(tests).map((t) => t.id)).toEqual(['new', 'unknown', 'known', 'aside'])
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

  it('says the text of the first test that it lists, and keeps the ones that differ from it', () => {
    const said = {
      ...group('K', ['old', 'old2', 'fresh']),
      message: 'waited 5 s',
      others: { fresh: 'waited 7 s' },
    }
    const [all] = causesOf([said], tests)
    expect([all?.tests[0]?.id, all?.message]).toEqual(['fresh', 'waited 7 s'])
    expect(all?.own).toEqual({ old: 'waited 5 s', old2: 'waited 5 s' })
    const [part] = causesOf([said], tests.slice(0, 2))
    expect([part?.message, part?.own]).toEqual(['waited 5 s', {}])
  })

  it('leaves out a cause whose tests are filtered away or unknown', () => {
    expect(causesOf([group('X', ['gone'])], [e2eTest({ id: 'ok' })])).toEqual([])
  })

  it('counts the tests of a cause that a run too big to list whole leaves out', () => {
    const [cause, other] = causesOf(
      [group('X', ['a', 'b', 'c', 'c']), group('Y', ['z'])],
      [e2eTest({ id: 'a', outcome: 'failed' })],
      true,
    )
    expect([cause?.id, cause?.tests.length, cause?.more]).toEqual(['X', 1, 2])
    expect([other?.id, other?.tests.length, other?.more]).toEqual(['Y', 0, 1])
  })
})

const spec = (over: Partial<E2ESpec>): E2ESpec => ({
  framework: 'playwright',
  path: 'a.spec.ts',
  project: 'chromium',
  shards: [],
  duration_ms: 10,
  totals: totals({ tests: 2, passed: 2 }),
  not_run_reason: '',
  from_attempt: 0,
  ...over,
})
const stopped = 'stopped after 2 failed specs, as max-failures says'
const idle = (over: Partial<E2ESpec> = {}) =>
  spec({ totals: totals(), duration_ms: 0, not_run_reason: stopped, ...over })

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

  it('lists a file no machine started after the ones that failed, as not run and with the reason', () => {
    const failed = spec({ path: 'z.spec.ts', totals: totals({ tests: 1, failed: 1 }) })
    const rows = specRows([spec({}), idle({ path: 'b.spec.ts' }), failed], {})
    expect(rows.map((r) => r.path)).toEqual(['z.spec.ts', 'b.spec.ts', 'a.spec.ts'])
    expect(rows.map(specVerdict)).toEqual(['failed', 'not_run', 'passed'])
    expect(rows.map(notRunText)).toEqual([null, `Not run: ${stopped}`, null])
  })

  it('names the projects a file never started for when it ran for others', () => {
    const [row] = specRows([spec({}), idle({ project: 'firefox' })], {})
    expect(row && specVerdict(row)).toBe('passed')
    expect(row && notRunText(row)).toBe(`Not run in firefox: ${stopped}`)
  })
})

const keptOf = (...specs: Partial<E2ESpec>[]): string | null | undefined =>
  specRows(specs.map(spec), {}).map(keptText)[0]

describe('keptText', () => {
  it('names the earlier attempt of the run that the results of a file are from', () => {
    expect(keptOf({ from_attempt: 1 }, { project: 'firefox', from_attempt: 1 })).toBe('From attempt 1')
    expect(keptOf({ from_attempt: 2 }, { project: 'firefox', from_attempt: 1 })).toBe('From attempts 1, 2')
    expect(keptOf({}, { project: 'firefox' })).toBeNull()
  })

  it('names the projects when others have a result of this attempt', () => {
    expect(keptOf({}, { project: 'firefox', from_attempt: 1 })).toBe('From attempt 1 in firefox')
  })
})

describe('failureStep', () => {
  const listed = [
    e2eTest({ id: 'f2', outcome: 'failed' }),
    e2eTest({ id: 'ok' }),
    e2eTest({ id: 'f1', outcome: 'failed' }),
    e2eTest({ id: 'f3', outcome: 'failed' }),
  ]

  it('steps through the failed tests in the order of the list on screen', () => {
    expect(failureStep(listed, 'f1')).toEqual({ at: 2, total: 3, prev: 'f2', next: 'f3' })
    expect(failureStep(listed, 'f2')).toMatchObject({ prev: null, next: 'f1' })
    expect(failureStep(listed, 'f3')).toMatchObject({ prev: 'f1', next: null })
  })

  it('leads from a test that passed to the first failure', () => {
    expect(failureStep(listed, 'ok')).toEqual({ at: 0, total: 3, prev: null, next: 'f2' })
  })

  it('counts a test once when two causes list it', () => {
    expect(failureStep([...listed, ...listed], 'f2').total).toBe(3)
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

describe('the configuration for an artifact with another name', () => {
  it('reads the artifact and the ones of the other shards', () => {
    expect(globOf('record')).toBe('record')
    expect(globOf('shard-1-of-12')).toBe('shard-*-of-*')
    expect(globOf('web-1.2.3')).toBe('web-*')
  })

  it('never becomes a pattern that reads everything or that is not valid', () => {
    expect(globOf('42')).toBe('42')
    expect(globOf('ui [chrome]')).toBe('ui \\[chrome]')
  })

  it('keeps the patterns in effect', () => {
    expect(globsText(['*junit*', '*cypress*'], 'record-3')).toBe(
      'tests:\n  artifact_globs:\n    - "*junit*"\n    - "*cypress*"\n    - "record-*"',
    )
  })
})

describe('what was left out of a report', () => {
  it('is said in words, with the artifact when it is known', () => {
    expect(coverageText(note('too_large', { artifact: 'videos' }))).toBe(
      'videos is over the size limit and was not read.',
    )
    expect(coverageText(note('expired'))).toMatch(/^An artifact expired/)
    expect(coverageText(note('truncated', { count: 40 }))).toContain('40 more were')
  })

  it('has a sentence for every reason of the contract', () => {
    const listed = /`coverage` notes what was left out \(([^)]*)\)/.exec(contract)?.[1] ?? ''
    const reasons = [...listed.matchAll(/`([a-z_]+)`/g)].map((m) => m[1] ?? '')
    expect(reasons.length).toBeGreaterThan(12)
    const silent = reasons.filter((r) => coverageText(note(r)) === null)
    expect(silent).toEqual(['missing_shard', 'other_names'])
  })

  it('counts the files a shard never started, by the word of their tool', () => {
    expect(coverageText(note('never_started', { shard: 2, count: 3, framework: 'cypress' }))).toBe(
      'Shard 2 never started 3 specs, so their tests are not in the totals.',
    )
    expect(coverageText(note('never_started', { count: 1 }))).toMatch(/^A machine never started 1 file,/)
    expect(coverageText(note('never_started', { framework: 'go' }))).toMatch(/never started some packages,/)
  })

  it('counts one as one', () => {
    expect(coverageText(note('truncated', { count: 1 }))).toContain('1 more was')
    expect(coverageText(note('junit_only', { count: 1 }))).toMatch(/^1 test came from a JUnit file only/)
    expect(coverageText(note('duplicate_test', { count: 1 }))).toMatch(/^1 test ran on more than one machine/)
    expect(coverageText(note('duplicate_test', { count: 119 }))).toMatch(/^119 tests ran on/)
  })

  it('is told beside the tool it concerns, or beside each one when it concerns the run', () => {
    const own = note('truncated', { framework: 'cypress' })
    const all = note('expired')
    expect(notesFor([own, all], 'cypress')).toEqual([own, all])
    expect(notesFor([own, all], 'playwright')).toEqual([all])
  })

  it('starts with what the totals lack', () => {
    const notes = ['other_attempt', 'ran_again', 'duplicate_test', 'never_started'].map((r) => note(r))
    expect(notesFor(notes, 'cypress').map((c) => c.reason)).toEqual([
      'ran_again',
      'never_started',
      'other_attempt',
      'duplicate_test',
    ])
  })

  it('says the same thing once', () => {
    const left = ['shard-1', 'shard-2'].map((artifact) => note('other_attempt', { artifact }))
    expect(notesText([...left, note('missing_shard'), note('failed', { artifact: 'shard-3' })])).toEqual([
      'Uploads of other attempts of this run are not counted here.',
      'shard-3 could not be read.',
    ])
  })

  it('tells an old report that a new one should have replaced from one that may be out of date', () => {
    expect(coverageText(note('ran_again', { artifact: 'shard-1' }))).toBe(
      'The job behind shard-1 had to run again in this attempt and has left no new report, so the old one is not counted.',
    )
    expect(coverageText(note('maybe_ran_again', { artifact: 'shard-1' }))).toBe(
      'shard-1 is from an earlier attempt of this run. It is not known whether its job ran again.',
    )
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

  it('does not give up on a shard while the run goes', () => {
    expect(missingText({ total: 3, reported: [1], missing: [2, 3] }, true)).toBe(
      'Shards 2, 3 of 3 sent no report yet, so the totals are partial.',
    )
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

const keeps = (over: Partial<Carried>): Carried => ({
  from_attempt: 1,
  shards: [],
  specs: 1,
  tests: 3,
  ...over,
})
const carriedOf = (tests: number, ...carried: Carried[]): string | null =>
  carriedText({ totals: totals({ tests }), carried })

describe('what a report keeps of earlier attempts of the run', () => {
  it('counts the tests and names the shards without a newer report', () => {
    expect(carriedOf(4, keeps({ shards: [1] }))).toBe(
      '3 of 4 tests are from attempt 1 of this run, with all of shard 1.',
    )
    expect(carriedOf(9, keeps({ shards: [1, 3] }))).toMatch(/, with all of shards 1, 3\.$/)
    expect(carriedOf(4, keeps({ tests: 1 }))).toBe('1 of 4 tests is from attempt 1 of this run.')
  })

  it('tells several attempts apart', () => {
    expect(
      carriedOf(400, keeps({ tests: 200, shards: [1, 2] }), keeps({ from_attempt: 2, tests: 100 })),
    ).toBe(
      '300 of 400 tests are from earlier attempts of this run: 200 from attempt 1, with all of shards 1, 2; 100 from attempt 2.',
    )
  })

  it('says that the attempt has no result of its own', () => {
    expect(carriedOf(3, keeps({ shards: [1] }))).toBe(
      'Every result is from attempt 1 of this run; this attempt has none of its own.',
    )
    expect(carriedOf(5, keeps({}), keeps({ from_attempt: 2, tests: 2 }))).toMatch(
      /^Every result is from attempts 1, 2 of/,
    )
  })

  it('does not count a test that only some machines kept', () => {
    expect(carriedOf(4, keeps({ tests: 0, specs: 0 }))).toBe(
      'The results of some machines are from attempt 1 of this run.',
    )
    expect(carriedOf(4, keeps({}), keeps({ from_attempt: 2, tests: 0 }))).toMatch(
      /^3 of 4 tests are from attempt 1 of/,
    )
  })

  it('is nothing when the attempt ran every test', () => {
    expect(carriedOf(4)).toBeNull()
  })
})

const span = (over: Partial<Span>): Span => ({
  test: 'a',
  spec: 's',
  project: 'p',
  title: 't',
  attempt: 0,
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
  machine: '',
  parallel: 0,
  job_id: 0,
  busy_ms,
  from_attempt: 0,
  spans,
})
const names = (lanes: Lane[]) => machinesOf(lanes).flatMap((m) => m.lanes.map((l) => laneName(m, l)))
const onMachine = (over: Partial<Lane>, from: number, length: number): Lane => ({
  ...lane(length, [span({ offset_ms: from, duration_ms: length })]),
  ...over,
})

describe('the timeline of a run', () => {
  it('counts as idle what a lane did not work while its machine was up', () => {
    expect(idleMs(lane(300, []), { from: 5000, total: 1000 })).toBe(700)
    expect(idleMs(lane(1200, []), { from: 0, total: 1000 })).toBe(0)
  })

  it('never counts the wait before a machine starts as idle', () => {
    const [first, late] = machinesOf([
      onMachine({ shard: 1, machine: 'a-1' }, 0, 6000),
      onMachine({ shard: 2, machine: 'a-2' }, 14_000, 6000),
    ])
    expect(first?.up).toEqual({ from: 0, total: 6000 })
    expect(late?.up).toEqual({ from: 14_000, total: 6000 })
  })

  it('puts the workers of one machine together, from its first start to its last end', () => {
    const slots = [
      onMachine({ shard: 1, machine: 'a-1', parallel: 0 }, 100, 300),
      onMachine({ shard: 1, machine: 'a-1', parallel: 1 }, 200, 500),
    ]
    const [m, ...rest] = machinesOf(slots)
    expect(rest).toEqual([])
    expect(m?.up).toEqual({ from: 100, total: 600 })
    expect(m && slots.map((l) => laneName(m, l))).toEqual([
      'Shard 1, worker slot 0',
      'Shard 1, worker slot 1',
    ])
  })

  it('names a machine by its shard, and by its report when that does not tell it apart', () => {
    expect(
      names([
        onMachine({ machine: 'blob-report-setup' }, 0, 1),
        onMachine({ shard: 1, machine: 'blob-report-chromium-1' }, 0, 1),
        onMachine({ shard: 1, machine: 'blob-report-firefox-1' }, 0, 1),
        onMachine({ shard: 2, machine: 'blob-report-chromium-2' }, 0, 1),
      ]),
    ).toEqual([
      'blob-report-setup',
      'Shard 1, blob-report-chromium-1',
      'Shard 1, blob-report-firefox-1',
      'Shard 2',
    ])
    const packed = { shard: 1, machine: 'cypress-1', parallel: null }
    expect(names([onMachine(packed, 0, 1), onMachine(packed, 0, 1)])).toEqual([
      'Shard 1, lane 1',
      'Shard 1, lane 2',
    ])
  })

  it('tells the machines of an earlier attempt of the run from those of this one', () => {
    expect(
      names([
        onMachine({ shard: 1, machine: 'cypress-1' }, 0, 1),
        onMachine({ shard: 1, machine: 'cypress-1', from_attempt: 1 }, 0, 1),
        onMachine({ shard: 2, machine: 'chrome-2', parallel: 0 }, 0, 1),
        onMachine({ shard: 2, machine: 'firefox-2', parallel: 0, from_attempt: 2 }, 0, 1),
        onMachine({ shard: 2, machine: 'firefox-2', parallel: 1, from_attempt: 2 }, 0, 1),
        onMachine({ label: 'Worker slot 0', from_attempt: 1 }, 0, 1),
      ]),
    ).toEqual([
      'Shard 1',
      'Shard 1, from attempt 1',
      'Shard 2, chrome-2',
      'Shard 2, firefox-2, worker slot 0, from attempt 2',
      'Shard 2, firefox-2, worker slot 1, from attempt 2',
      'Worker slot 0, from attempt 1',
    ])
  })

  it('compares the longest machine with an even split, only when every machine reported', () => {
    const machines = machinesOf([
      onMachine({ shard: 1, machine: 'a-1' }, 0, 8000),
      onMachine({ shard: 2, machine: 'a-2' }, 12_000, 4000),
    ])
    expect(balanceText(machines, { total: 2, reported: [1, 2], missing: [] })).toBe(
      'Longest machine 8.0s, even split 6.0s',
    )
    expect(balanceText(machines, { total: 3, reported: [1, 2], missing: [3] })).toBeNull()
    expect(balanceText(machines.slice(0, 1), null)).toBeNull()
  })

  it('leaves the work of an earlier attempt of the run out of that comparison', () => {
    const machines = machinesOf([
      onMachine({ shard: 1, machine: 'a-1' }, 0, 8000),
      onMachine({ shard: 2, machine: 'a-2' }, 0, 4000),
      onMachine({ shard: 3, machine: 'a-3', from_attempt: 1 }, 0, 90_000),
    ])
    expect(balanceText(machines, null)).toBe('Longest machine 8.0s, even split 6.0s')
    expect(balanceText(machines.slice(1), null)).toBeNull()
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
    expect(lanesOf(both, 'cypress')).toEqual({ lanes: [cypress], axis: { from: 700, total: 230 }, took: 230 })
    const alone = { lanes: [cypress], duration_ms: 1000 }
    expect(lanesOf(alone, 'cypress').axis).toEqual({ from: 0, total: 1000 })
    expect(lanesOf(alone, 'playwright')).toEqual({ lanes: [], axis: { from: 0, total: 0 }, took: null })
  })

  it('draws the work of each attempt of the run from its own start, and counts only the time of this one', () => {
    const cypress: Lane = { ...lane(10, [span({})]), framework: 'cypress' }
    const again = onMachine({ shard: 2 }, 300, 1000)
    const kept = [
      onMachine({ shard: 1, from_attempt: 1 }, 7000, 2000),
      onMachine({ shard: 3, from_attempt: 1 }, 5000, 6000),
      onMachine({ shard: 4, from_attempt: 2 }, 900, 100),
    ]
    const { lanes, axis, took } = lanesOf(
      { lanes: [cypress, again, ...kept], duration_ms: 1300 },
      'playwright',
    )
    expect(lanes.map((l) => l.spans[0]?.offset_ms)).toEqual([0, 2000, 0, 0])
    expect(axis).toEqual({ from: 0, total: 6000 })
    expect(took).toBe(1000)
    expect(lanesOf({ lanes: [again, ...kept.slice(2)], duration_ms: 1300 }, 'playwright')).toMatchObject({
      axis: { from: 0, total: 1300 },
      took: 1300,
    })
    expect(lanesOf({ lanes: kept, duration_ms: 0 }, 'playwright').took).toBeNull()
  })
})

describe('facet', () => {
  it('orders the values by use, then by name, and drops the empty one', () => {
    expect(facet(['b', 'a', '', 'c', 'c'])).toEqual(['c', 'a', 'b'])
  })
})

describe('fileOf', () => {
  it('names a file without its folders, and a package without the module it is in', () => {
    expect(fileOf('cypress/e2e/checkout.cy.js')).toBe('checkout.cy.js')
    expect(fileOf('internal/sched')).toBe('internal/sched')
    expect(fileOf('github.com/versatile-sh/vtc/internal/sched')).toBe('internal/sched')
    expect(fileOf('github.com/versatile-sh/vtc')).toBe('github.com/versatile-sh/vtc')
    expect(fileOf('com.acme.gateway')).toBe('com.acme.gateway')
    expect(fileOf('')).toBe('')
  })
})
