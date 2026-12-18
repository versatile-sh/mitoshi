import { describe, expect, it } from 'vite-plus/test'
import { analysis, view } from '../features/run/testViews'
import { isRunSummaries, isRunView, isTrendPoints } from './guards'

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
