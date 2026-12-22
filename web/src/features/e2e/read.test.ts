import { describe, expect, it } from 'vite-plus/test'
import fleet from '../../../public/demo/e2e.json'
import flakyTests from '../../../public/demo/e2e/tests-flaky.json'
import cardHistory from '../../../public/demo/e2e/history/ea9c3f6d3e0c34f917334f1b7ab7a895.json'
import specs from '../../../public/demo/e2e/specs.json'
import cypress from '../../../public/demo/run/e2e-cypress.json'
import junit from '../../../public/demo/run/e2e-junit.json'
import playwright from '../../../public/demo/run/e2e.json'
import card from '../../../public/demo/run/e2e/test/ea9c3f6d3e0c34f917334f1b7ab7a895.json'
import timeline from '../../../public/demo/run/e2e/timeline.json'
import {
  readFleet,
  readHistory,
  readPast,
  readReport,
  readSpecs,
  readTestDetail,
  readTestRow,
  readTests,
  readTimeline,
} from './read'

describe('readReport', () => {
  it('reads the sample of the contract whole', () => {
    const report = readReport(playwright)
    const run = report.runs[0]
    expect(report).toMatchObject({ repo: 'versatile-sh/vtc', can_read_detail: true })
    expect(run?.tests).toHaveLength(playwright.runs[0]?.tests.length ?? 0)
    expect(run?.totals).toEqual(playwright.runs[0]?.totals)
    expect(run?.shards).toEqual({ total: 3, reported: [1, 2], missing: [3] })
    expect(run?.tests.every((t) => t.id !== '' && t.title_path.length > 0)).toBe(true)
    expect(readReport(cypress).runs[0]?.framework).toBe('cypress')
  })

  it('keeps what a JUnit report cannot tell unknown, never zero', () => {
    const run = readReport(junit).runs[0]
    expect(run?.limited).toBe(true)
    expect(run?.totals).toMatchObject({ flaky: null, not_run: null })
    expect(run?.tests.every((t) => t.retries === null)).toBe(true)
  })

  it('reads a run without browser tests and a body that is not a report as no run', () => {
    expect(readReport({ repo: 'o/r', runs: [], coverage: [] }).runs).toEqual([])
    for (const body of [null, 'x', [], { runs: 'none' }]) expect(readReport(body).runs).toEqual([])
  })

  it('reads what the attempt kept of earlier ones, and nothing when the server names none', () => {
    const carried = [{ from_attempt: 1, shards: [2], specs: 1, tests: 3 }]
    const [kept, own] = readReport({
      runs: [
        { carried, specs: [{ from_attempt: 1 }], tests: [{ from_attempt: 1 }] },
        { specs: [{}], tests: [{}] },
      ],
    }).runs
    expect(kept?.carried).toEqual(carried)
    expect([kept, own].map((r) => [r?.specs[0]?.from_attempt, r?.tests[0]?.from_attempt])).toEqual([
      [1, 1],
      [0, 0],
    ])
    expect(own?.carried).toEqual([])
    expect(
      readTestDetail({ attempts: [{ from_attempt: 1 }, {}] }).attempts.map((a) => a.from_attempt),
    ).toEqual([1, 0])
  })

  it('tells a run that goes, with or without a machine that reported, from one that ended', () => {
    expect(readReport({ machines: [] }).machines).toEqual([])
    expect(readReport({}).machines).toBeUndefined()
    const sent = {
      framework: 'cypress',
      machine: 'e2e (1)',
      shard: 1,
      specs: 4,
      totals: { tests: 9, flaky: null },
    }
    const jobs = [{ job_id: 7, specs: 4, totals: { tests: 9 } }]
    const trouble = [{ test: 'a', at: '2026-12-21T12:00:00Z' }, { test: 'b' }]
    expect(readReport({ machines: [{ ...sent, jobs, trouble }] }).machines).toMatchObject([
      { ...sent, projects: [], jobs, trouble: [trouble[0], { test: 'b', at: null }] },
    ])
  })

  it('does not open the detail unless the server says the reader may', () => {
    expect(readReport({}).can_read_detail).toBe(false)
    expect(readReport({ can_read_detail: 'yes' }).can_read_detail).toBe(false)
  })

  it('takes a Jira project only with an address a link can use', () => {
    const jira = { site: 'https://jira.example.com', project: 10000, issue_type: 10004 }
    expect(readReport({ jira }).jira).toEqual(jira)
    expect(readReport({}).jira).toBeNull()
    expect(readReport({ jira: { ...jira, site: 'javascript:alert(1)' } }).jira).toBeNull()
  })
})

describe('readTestRow', () => {
  it('drops a sign or an age it does not know and keeps the others', () => {
    const row = readTestRow({
      outcome: 'failed',
      flaky_reasons: ['brand_new', 'mixed_on_commit'],
      failure: 'ancient',
      retries: 'two',
    })
    expect(row).toMatchObject({ flaky_reasons: ['mixed_on_commit'], failure: null, retries: null })
  })

  it('never reads an outcome it does not know as passed', () => {
    expect(readTestRow({ outcome: 'exploded' }).outcome).toBe('not_run')
  })
})

describe('the notes of a report', () => {
  it('belong to one tool only when the server says so', () => {
    const notes = readReport({
      coverage: [
        { reason: 'expired' },
        { reason: 'duplicate_test', framework: 'cypress', count: 2 },
        { reason: 'other_names', count: 1, names: ['record'], patterns: ['*junit*'] },
      ],
    }).coverage
    expect(notes.map((c) => c.framework)).toEqual([null, 'cypress', null])
    expect(notes[2]).toMatchObject({ names: ['record'], patterns: ['*junit*'] })
  })
})

describe('readTestDetail', () => {
  it('reads each attempt with its error, steps and media', () => {
    const detail = readTestDetail(card)
    expect(detail.attempts.map((a) => a.retry)).toEqual([0, 1, 2])
    expect(new Set(detail.attempts.map((a) => a.machine))).toEqual(new Set(['blob-report-2']))
    expect(detail.attempts[0]?.errors[0]?.message).toContain('toHaveText')
    expect(detail.attempts[0]?.steps.some((s) => s.failed)).toBe(true)
    expect(detail.attempts[0]?.media.map((m) => m.kind).toSorted()).toEqual([
      'image',
      'image',
      'trace',
      'video',
    ])
  })

  it('keeps an attempt without times or worker unknown, and an unknown status never passed', () => {
    const [a] = readTestDetail({ attempts: [{ status: 'odd', worker: null }] }).attempts
    expect(a).toMatchObject({ status: 'interrupted', started_at: null, duration_ms: null, worker: null })
  })

  it('treats a file as not available unless the server says it is', () => {
    const detail = readTestDetail({ attempts: [{ media: [{ id: 'm', kind: 'sculpture', role: 'x' }] }] })
    expect(detail.attempts[0]?.media[0]).toMatchObject({ kind: 'other', role: null, available: false })
  })
})

describe('readTimeline', () => {
  it('reads a lane per worker with its bars', () => {
    const t = readTimeline(timeline)
    expect(t.lanes).toHaveLength(timeline.lanes.length)
    expect(t.lanes.every((l) => l.spans.length > 0 && l.label !== '')).toBe(true)
    expect(t.unit).toBe('test')
    expect(t.lanes.every((l) => l.machine !== '' && l.parallel !== null)).toBe(true)
  })

  it('leaves the worker slot of a report without one unknown', () => {
    expect(readTimeline({ lanes: [{ id: 'a', parallel: null }] }).lanes[0]?.parallel).toBeNull()
  })
})

describe('the lists over time', () => {
  it('read the samples whole, with their cursor', () => {
    expect(readFleet(fleet).runs).toHaveLength(fleet.runs.length)
    expect(readSpecs(specs).specs).toHaveLength(specs.specs.length)
    expect(readTests(flakyTests).tests).toHaveLength(flakyTests.tests.length)
    expect(readFleet({ next: 'abc' }).next).toBe('abc')
    expect(readFleet({}).next).toBe('')
  })

  it('keep a time nothing measured unknown', () => {
    expect(readTestRow({ duration_ms: null }).duration_ms).toBeNull()
    expect(readPast({ duration_ms: null }).duration_ms).toBeNull()
    const untimed = { p50_ms: null, p95_ms: null }
    expect(readTests({ tests: [untimed] }).tests[0]).toMatchObject(untimed)
    expect(readSpecs({ specs: [untimed] }).specs[0]).toMatchObject(untimed)
  })

  it('keep a rate no run could tell unknown', () => {
    expect(readFleet({ pass_rate: null, trend: [{ day: 'd', flaky_rate: null }] })).toMatchObject({
      pass_rate: null,
      flaky_rate: null,
      trend: [{ flaky_rate: null }],
    })
  })

  it('keep the size of a day without a whole report unknown', () => {
    const trend = [
      { day: 'd', tests: 26, specs: 5 },
      { day: 'e', tests: null, specs: null },
    ]
    expect(readFleet({ trend }).trend).toMatchObject(trend)
  })
})

describe('readHistory', () => {
  it('reads the past results, the first of the present failures and the other projects', () => {
    const h = readHistory(cardHistory)
    expect(h.results).toHaveLength(cardHistory.results.length)
    expect(h.first_failing?.outcome).toBe('failed')
    expect(h.projects.length).toBeGreaterThan(0)
  })

  it('has no first failure for a test that does not fail now', () => {
    expect(readHistory({ first_failing: null }).first_failing).toBeNull()
  })
})
