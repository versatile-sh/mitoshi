import { describe, expect, it } from 'vite-plus/test'
import { sourcesOf } from './sources'
import { e2eRun, e2eTest } from './testData'
import type { E2EReport } from './types'

const report = (over: Partial<E2EReport> = {}): E2EReport => ({
  repo: 'o/r',
  run_id: 9,
  run_attempt: 1,
  runs: [e2eRun({ tests: [e2eTest({ id: 'pay' })] })],
  coverage: [],
  base_branch: 'main',
  can_read_detail: true,
  jira: null,
  ...over,
})

const empty = report({ runs: [] })
const machines: NonNullable<E2EReport['machines']> = []

const pick = (over: Partial<Parameters<typeof sourcesOf>[0]> = {}) =>
  sourcesOf({
    report: report(),
    unread: false,
    over: false,
    watched: false,
    hasLive: true,
    hasUnit: false,
    focus: {},
    ...over,
  })

const values = (over: Parameters<typeof pick>[0]) => pick(over).sources.map((s) => s.value)

describe('sourcesOf', () => {
  it('puts the other views of the tests last, and opens one only when the address names it', () => {
    const more = [{ value: 'interface', label: 'Interface' }]
    expect(values({ over: true, hasLive: false, hasUnit: true, more })).toEqual([
      'playwright',
      'unit',
      'interface',
    ])
    expect(pick({ over: true, hasLive: false, more }).source).toBe('playwright')
    expect(pick({ more, focus: { tool: 'interface' } }).source).toBe('interface')
    expect(pick({ over: true, hasLive: false, focus: { tool: 'interface' } }).source).toBe('playwright')
  })

  describe('without a report, in a run that has other views', () => {
    const more = [{ value: 'interface', label: 'Interface' }]
    const over = { over: true, hasLive: false, more }

    it('opens on what it has, and offers the report to say how one is uploaded', () => {
      expect(pick({ ...over, report: empty })).toMatchObject({
        source: 'interface',
        sources: [{ value: 'report', label: 'Report' }, ...more],
      })
      expect(pick({ ...over, report: empty, focus: { tool: 'report' } }).source).toBe('report')
    })

    it('opens on the report when the server knows why it is missing', () => {
      const note = { reason: 'other_names', artifact: '', framework: null, shard: 0, patterns: [] }
      const coverage = [{ ...note, count: 1, names: ['results'] }]
      expect(pick({ ...over, report: report({ runs: [], coverage }) }).source).toBe('report')
    })

    it('says nothing of a report that could not be read', () => {
      expect(values({ ...over, report: undefined })).toEqual(['interface'])
    })
  })

  describe('while the run goes', () => {
    it('opens on what comes live, beside each tool that reported', () => {
      expect(pick({ report: report({ machines }), hasUnit: true })).toEqual({
        live: true,
        source: 'live',
        sources: [
          { value: 'live', label: 'Live' },
          { value: 'playwright', label: 'Playwright' },
          { value: 'unit', label: 'By job' },
        ],
      })
    })

    it('offers the report before one arrives, so that how to upload it can be read', () => {
      expect(values({ report: undefined, unread: true })).toEqual(['live', 'report'])
      expect(values({ report: report({ runs: [], machines }) })).toEqual(['live', 'report'])
    })

    it('opens the test a link names in the tool that has it', () => {
      expect(pick({ focus: { test: 'pay' } }).source).toBe('playwright')
      expect(pick({ focus: { tool: 'live', test: 'pay' } }).source).toBe('playwright')
      expect(pick({ focus: { tool: 'live', test: 'gone' } }).source).toBe('live')
    })

    it('opens on the report once it is the final one, also before the page knows that the run ended', () => {
      expect(pick({ report: report({ machines }) }).source).toBe('live')
      expect(pick().source).toBe('playwright')
    })

    it('goes from the report asked for to the tool that sent it', () => {
      expect(pick({ report: empty, focus: { tool: 'report' } }).source).toBe('report')
      expect(pick({ focus: { tool: 'report' } }).source).toBe('playwright')
    })
  })

  describe('once the run is over', () => {
    it('opens on its report and offers nothing else', () => {
      expect(pick({ over: true })).toEqual({
        live: false,
        source: 'playwright',
        sources: [{ value: 'playwright', label: 'Playwright' }],
      })
    })

    it('shows no live result while the report is still read', () => {
      expect(pick({ over: true, report: undefined, unread: true })).toMatchObject({
        live: false,
        sources: [],
      })
    })

    it('keeps what the reader watched, beside the report it opens on', () => {
      const { sources, source } = pick({ over: true, watched: true })
      expect(sources.map((s) => s.label)).toEqual(['While it ran', 'Playwright'])
      expect(source).toBe('playwright')
    })

    it('stays on what the reader watched until the last report is in', () => {
      expect(pick({ over: true, watched: true, report: report({ machines }) }).source).toBe('live')
    })

    it('shows what came live when no report has a test', () => {
      expect(pick({ over: true, report: empty })).toMatchObject({ live: true, source: 'live' })
      expect(pick({ over: true, report: undefined })).toMatchObject({ live: true, source: 'live' })
    })

    it('opens on what came live when the address names it', () => {
      expect(pick({ over: true, focus: { tool: 'live' } })).toMatchObject({ live: true, source: 'live' })
    })
  })

  describe('with several tools in the report', () => {
    const both = report({
      runs: [e2eRun({ tests: [e2eTest({ id: 'pay' })] }), e2eRun({ framework: 'go' })],
    })

    it('opens on all of them together, and offers each', () => {
      const { sources, source } = pick({ over: true, hasLive: false, report: both })
      expect(sources).toEqual([
        { value: 'all', label: 'All' },
        { value: 'playwright', label: 'Playwright' },
        { value: 'go', label: 'Go' },
      ])
      expect(source).toBe('all')
    })

    it('opens one when the address names it, and a linked test in all of them', () => {
      const opened = [{ tool: 'go' }, { test: 'pay' }, { tool: 'all' }].map(
        (focus) => pick({ over: true, hasLive: false, report: both, focus }).source,
      )
      expect(opened).toEqual(['go', 'all', 'all'])
    })

    it('has no such choice for a run with one tool, whatever the address asks for', () => {
      expect(pick({ over: true, hasLive: false, focus: { tool: 'all' } })).toMatchObject({
        source: 'playwright',
        sources: [{ value: 'playwright' }],
      })
    })
  })

  describe('without a browser suite that sends its results', () => {
    it('has the tools that reported and the unit tests, as the run goes and after it', () => {
      for (const over of [false, true])
        expect(pick({ over, hasLive: false, hasUnit: true })).toMatchObject({
          live: false,
          source: 'playwright',
          sources: [{ value: 'playwright' }, { value: 'unit' }],
        })
    })

    it('has no source when nothing reported, also for an address that names one', () => {
      for (const tool of ['live', 'report', 'cypress'])
        expect(pick({ hasLive: false, report: empty, focus: { tool } })).toMatchObject({
          live: false,
          source: undefined,
          sources: [],
        })
    })
  })
})
