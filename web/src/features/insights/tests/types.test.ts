import { describe, expect, it } from 'vite-plus/test'
import { readTests } from './types'

describe('readTests', () => {
  describe('with a body that is not an object', () => {
    it('reads as an empty report', () => {
      const r = readTests(null)
      expect(r.slowest).toEqual([])
      expect(r.coverage.runs_with_reports).toBe(0)
    })
  })

  describe('with rows and coverage', () => {
    it('keeps the valid rows and the coverage counts', () => {
      const r = readTests({
        slowest: [{ repo: 'o/r', suite: 's', name: 't', p95_s: 2, runs: 3 }, 7],
        failing: [],
        flaky: [],
        coverage: {
          runs_scanned: 4,
          runs_with_reports: 3,
          runs_without_reports: 1,
          globs: ['*junit*'],
          truncated: true,
        },
      })
      expect(r.slowest).toHaveLength(1)
      expect(r.slowest[0]?.p95_s).toBe(2)
      expect(r.coverage).toMatchObject({ runs_without_reports: 1, truncated: true, globs: ['*junit*'] })
    })
  })

  describe('with the project of a browser test and reports that were left out', () => {
    it('keeps both, and reads a body of an older server without them', () => {
      const row = { repo: 'o/r', suite: 's', name: 't' }
      const skipped = [{ reason: 'expired', count: 1 }]
      const r = readTests({ slowest: [{ ...row, project: 'webkit' }, row], coverage: { skipped } })
      expect(r.slowest[0]?.project).toBe('webkit')
      expect(r.slowest[1]).not.toHaveProperty('project')
      expect(r.coverage.skipped).toEqual(skipped)
      expect(readTests({}).coverage.skipped).toEqual([])
    })
  })

  describe('with vtc fields', () => {
    it('reads the cache summary and the per-test retries', () => {
      const r = readTests({
        slowest: [{ repo: 'o/r', suite: 's', name: 't', cached: 2, retries: 3, vtc: true }],
        vtc: { records: 2, runs: 1, cache_units: 10, cache_hits: 5, hit_rate: 0.5, saved_ms: 4000 },
      })
      expect(r.slowest[0]).toMatchObject({ cached: 2, retries: 3, vtc: true })
      expect(r.vtc).toMatchObject({ records: 2, hit_rate: 0.5, saved_ms: 4000 })
    })

    it('reads a body without them as no vtc data', () => {
      const r = readTests({ slowest: [{ repo: 'o/r', suite: 's', name: 't' }] })
      expect(r.slowest[0]).toMatchObject({ cached: 0, retries: 0, vtc: false })
      expect(r.vtc.records).toBe(0)
    })
  })
})
