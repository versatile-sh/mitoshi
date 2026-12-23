import { describe, expect, it } from 'vite-plus/test'
import { commitsOf, flipPct, flipTone, impactOf, observationsOf, runsOf, testKey } from './derive'
import type { Observation } from './types'

const obs = (run_id: number, status: Observation['status'], flip = false): Observation => ({
  run_id,
  attempt: 1,
  run_number: 0,
  sha: 's',
  workflow: 'ci',
  branch: 'main',
  at: '',
  status,
  flip,
})

describe('flipPct', () => {
  describe('with a rare flip', () => {
    it('never reads as zero', () => {
      expect(flipPct(0.004)).toBe('1%')
      expect(flipPct(0)).toBe('0%')
      expect(flipPct(2 / 3)).toBe('67%')
    })
  })
})

describe('flipTone', () => {
  describe('by rate', () => {
    it('warns from a fifth and turns to danger at a half', () => {
      expect(flipTone(0.1)).toBe('neutral')
      expect(flipTone(0.2)).toBe('warn')
      expect(flipTone(0.5)).toBe('danger')
    })
  })
})

describe('runsOf', () => {
  it('counts a run once when one attempt or report failed and another passed', () => {
    const again = { ...obs(7, 'passed', true), attempt: 2 }
    expect(runsOf([again, obs(7, 'failed', true), obs(6, 'error')])).toMatchObject([
      { id: 7, attempt: 2, sha: 's', branch: 'main', outcome: 'flaky' },
      { id: 6, attempt: 1, sha: 's', branch: 'main', outcome: 'failed' },
    ])
  })

  it('says that a run needed a retry when only its report tells of the failed try', () => {
    const own = { ...obs(7, 'passed', true), retried: true }
    expect(runsOf([own, obs(6, 'passed', true)]).map((r) => r.outcome)).toEqual(['flaky', 'passed'])
  })

  it('keeps the browser projects of one run apart', () => {
    expect(runsOf([inProject(7, 'chromium'), inProject(7, 'firefox')])).toHaveLength(2)
  })
})

describe('commitsOf', () => {
  it('tells a commit with a run of each result from one whose run passed on a retry', () => {
    const seen = [
      obs(3, 'passed', true),
      obs(2, 'failed', true),
      { ...obs(1, 'passed', true), sha: 'b', retried: true },
    ]
    expect(commitsOf(seen)).toMatchObject([
      { sha: 's', flip: true, both: true },
      { sha: 'b', flip: true, both: false },
    ])
  })
})

const inProject = (run_id: number, project: string): Observation => ({ ...obs(run_id, 'passed'), project })

describe('the same test under two browser projects', () => {
  const row = { repo: 'o/r', suite: 's', name: 'n' }

  it('is two rows', () => {
    expect(testKey({ ...row, project: 'chromium' })).not.toBe(testKey({ ...row, project: 'firefox' }))
    expect(testKey(row)).toBe('o/r s n')
  })

  it('shows the observations of its own project, and every one when it names none', () => {
    const all = [inProject(1, 'chromium'), inProject(2, 'firefox'), obs(3, 'failed')]
    expect(observationsOf({ project: 'firefox' }, all).map((o) => o.run_id)).toEqual([2])
    expect(observationsOf({}, all)).toHaveLength(3)
  })
})

describe('impactOf', () => {
  describe('with failed, errored and passing runs', () => {
    it('counts the runs that ended failed, not one that passed in the end', () => {
      const seen = [obs(1, 'failed'), obs(2, 'passed'), obs(2, 'failed'), obs(3, 'error'), obs(4, 'skipped')]
      expect(impactOf(runsOf(seen))).toEqual({ failed: 2, total: 4 })
    })
  })

  describe('without observations', () => {
    it('is zero of zero', () => {
      expect(impactOf([])).toEqual({ failed: 0, total: 0 })
    })
  })
})
