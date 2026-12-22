import { describe, expect, it } from 'vite-plus/test'
import { readFlaky, readFlakyHistory } from './types'

describe('readFlaky', () => {
  describe('with a body that is not an object', () => {
    it('reads as an empty report', () => {
      const r = readFlaky(null)
      expect(r.tests).toEqual([])
      expect(r.quarantined).toEqual([])
      expect(r.coverage.runs_with_reports).toBe(0)
    })
  })

  describe('with rows and a quarantined test', () => {
    it('keeps the valid rows and the quarantine record', () => {
      const r = readFlaky({
        tests: [{ repo: 'o/r', suite: 's', name: 't', flips: 2, shas: 4, flip_rate: 0.5 }, { name: 'x' }, 7],
        quarantined: [
          {
            repo: 'o/r',
            suite: 's',
            name: 'q',
            quarantined: true,
            quarantine: { name: 'q', actor: 'ana', reason: 'issue 9' },
          },
        ],
        coverage: { runs_with_reports: 3, truncated: true, globs: ['*junit*', 5] },
      })
      expect(r.tests).toHaveLength(1)
      expect(r.tests[0]).toMatchObject({ flips: 2, shas: 4, flip_rate: 0.5, quarantined: false })
      expect(r.quarantined[0]?.quarantine).toMatchObject({ actor: 'ana', reason: 'issue 9' })
      expect(r.coverage).toMatchObject({ runs_with_reports: 3, truncated: true, globs: ['*junit*'] })
    })
  })
})

describe('the browser project of a flaky test', () => {
  it('is kept on the row and on its observations, and left out when the server sends none', () => {
    const row = { repo: 'o/r', suite: 's', name: 't' }
    const r = readFlaky({ tests: [{ ...row, project: 'firefox' }, row] })
    expect(r.tests[0]?.project).toBe('firefox')
    expect(r.tests[1]).not.toHaveProperty('project')
    const h = readFlakyHistory({ observations: [{ run_id: 1, status: 'passed', project: 'firefox' }] })
    expect(h.observations[0]?.project).toBe('firefox')
  })
})

describe('the reports a scan left out', () => {
  it('are read with their reason, and none for an older server', () => {
    const skipped = [{ reason: 'too_large', count: 2 }]
    expect(readFlaky({ tests: [], coverage: { skipped } }).coverage.skipped).toEqual(skipped)
    expect(readFlaky({ tests: [], coverage: {} }).coverage.skipped).toEqual([])
  })
})

describe('readFlakyHistory', () => {
  describe('with unknown statuses', () => {
    it('drops the observations it cannot read', () => {
      const h = readFlakyHistory({
        repo: 'o/r',
        observations: [
          { run_id: 4, status: 'failed', flip: true, sha: 'abc' },
          { run_id: 3, status: 'weird' },
          null,
        ],
      })
      expect(h.observations).toHaveLength(1)
      expect(h.observations[0]).toMatchObject({ run_id: 4, status: 'failed', flip: true, sha: 'abc' })
    })
  })
})
