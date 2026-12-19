import { describe, expect, it } from 'vite-plus/test'
import { refTarget } from './api'
import { adaptRef } from './ref'

describe('refTarget', () => {
  it('accepts only a plain /api path and returns it relative to the api root', () => {
    expect(refTarget('/api/runs')).toBe('runs')
    expect(refTarget('/api/run/diagnosis')).toBe('run/diagnosis')
  })

  it('refuses anything that could leave the api or reach another origin', () => {
    for (const path of [
      '',
      'api/runs',
      '/runs',
      '/api/',
      '/api/../admin',
      '/api/runs?x=1',
      '//evil.example/api/runs',
      'https://evil.example/api/runs',
      '/api/a/b/c',
      '/api/Runs',
    ])
      expect(refTarget(path), path).toBeNull()
  })
})

describe('adaptRef', () => {
  it('wraps a list of runs for the run table', () => {
    expect(adaptRef('list_runs', [{ id: 1 }], {})).toEqual({
      kind: 'run_summary',
      data: { runs: [{ id: 1 }] },
    })
    expect(adaptRef('list_runs', { runs: [] }, {})).toBeNull()
  })

  it('turns trend points into a series of durations', () => {
    const points = [
      { run_id: 1, created_at: '2026-01-01T00:00:00Z', duration_s: 60, conclusion: 'success' },
      { run_id: 2, created_at: '2026-01-02T00:00:00Z', duration_s: 90, conclusion: 'failure' },
    ]
    expect(adaptRef('get_trend', points, { repo: 'o/r' })).toEqual({
      kind: 'trend_series',
      data: { label: 'o/r run duration (s)', values: [60, 90] },
    })
    expect(adaptRef('get_trend', [{ nope: 1 }], {})).toBeNull()
  })

  it('wraps log lines with their total', () => {
    expect(adaptRef('search_logs', { lines: [{ t: 'x' }], total: 4 }, {})).toEqual({
      kind: 'log_hits',
      data: { lines: [{ t: 'x' }], total: 4 },
    })
    expect(adaptRef('search_logs', { total: 4 }, {})).toBeNull()
  })

  it('reads the run of a diagnosis from the query of the reference', () => {
    expect(adaptRef('get_diagnosis', { failures: [] }, { repo: 'o/r', id: '5', attempt: '2' })).toEqual({
      kind: 'diagnosis',
      data: { run: { repo: 'o/r', id: 5, attempt: 2 }, failures: [] },
    })
  })

  it('has no view for a tool it does not know', () => {
    expect(adaptRef('get_run', {}, {})).toBeNull()
    expect(adaptRef('brand_new_tool', {}, {})).toBeNull()
  })
})
