import { describe, expect, it } from 'vite-plus/test'
import { analysis, view } from '../features/run/testViews'
import { isAppConfig, isRunSummaries, isRunView, isStatsReport, isTrendPoints } from './guards'

describe('isRunView', () => {
  it('accepts a complete view', () => {
    expect(isRunView(view([]))).toBe(true)
  })
  it('rejects a view without totals', () => {
    expect(isRunView({ ...view([]), analysis: { ...analysis, totals: undefined } })).toBe(false)
  })
  it('rejects a view without a revision', () => {
    expect(isRunView({ ...view([]), rev: undefined })).toBe(false)
  })
})

describe('isRunSummaries', () => {
  const summary = {
    id: 1,
    repo: 'o/r',
    workflow: 'ci',
    status: 'completed',
    created_at: '2026-12-18T00:00:00Z',
    duration_s: 10,
    jobs_done: 1,
    jobs_total: 1,
    findings: 0,
  }
  it('accepts full summaries', () => {
    expect(isRunSummaries([summary])).toBe(true)
  })
  it('rejects a summary missing a field the table reads', () => {
    expect(isRunSummaries([{ ...summary, created_at: undefined }])).toBe(false)
  })
})

describe('isTrendPoints', () => {
  it('rejects a point without a duration', () => {
    expect(isTrendPoints([{ run_id: 1, created_at: 'x', conclusion: 'success' }])).toBe(false)
  })
})

describe('isAppConfig', () => {
  it('accepts a config with and without exports', () => {
    expect(isAppConfig({ mode: 'server', repos: [] })).toBe(true)
    expect(
      isAppConfig({
        mode: 'server',
        repos: [],
        exports: { prometheus: true, otlp: false, since: '2026-12-18T00:00:00Z', observed: 3 },
      }),
    ).toBe(true)
  })
  it('rejects an exports block with a field of the wrong type', () => {
    expect(isAppConfig({ mode: 'server', repos: [], exports: { since: 5 } })).toBe(false)
    expect(isAppConfig({ mode: 'server', repos: [], exports: 'on' })).toBe(false)
  })
})

describe('isStatsReport', () => {
  const report = {
    jobs: [
      {
        repo: 'o/r',
        workflow: 'ci',
        job: 'build',
        runs: 3,
        failed: 1,
        cancelled: 0,
        p50_s: 10,
        p95_s: 20,
        queue_p50_s: 1,
        billed_min: 4,
      },
    ],
    runners: [
      { runner: 'linux', os: 'linux', jobs: 3, runner_s: 90, billed_min: 3, cost_usd: null, queue_p50_s: 1 },
    ],
    coverage: { runs_considered: 3, runs_analysed: 3, runs_failed: 0, truncated: false },
  }
  it('accepts a full report with a null cost', () => {
    expect(isStatsReport(report)).toBe(true)
  })
  it('accepts empty lists', () => {
    expect(isStatsReport({ ...report, jobs: [], runners: [] })).toBe(true)
  })
  it('rejects a report without coverage or with a job missing a figure', () => {
    expect(isStatsReport({ ...report, coverage: undefined })).toBe(false)
    expect(isStatsReport({ ...report, jobs: [{ ...report.jobs[0], p95_s: undefined }] })).toBe(false)
  })
})
