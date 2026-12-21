import { describe, expect, it } from 'vite-plus/test'
import {
  flakyShares,
  flipPct,
  flipTone,
  historyPoints,
  impactOf,
  observationsOf,
  testKey,
} from './derive'
import type { FlakyTest, Observation } from './types'

const obs = (run_id: number, status: Observation['status'], flip = false): Observation => ({
  run_id,
  attempt: 1,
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

describe('historyPoints', () => {
  describe('with newest-first observations', () => {
    it('returns the bars oldest first with a tone per outcome', () => {
      const pts = historyPoints([obs(3, 'passed'), obs(2, 'failed', true), obs(1, 'skipped')])
      expect(pts.map((p) => p.tone)).toEqual(['neutral', 'danger', 'ok'])
      expect(pts[1]?.label).toContain('flipped')
      expect(pts[1]?.value).toBeGreaterThan(pts[2]?.value ?? 0)
    })
  })
})

const inProject = (run_id: number, project: string): Observation => ({ ...obs(run_id, 'passed'), project })

describe('the same test under two browser projects', () => {
  const row = { repo: 'o/r', suite: 's', name: 'n' }

  it('is two rows', () => {
    expect(testKey({ ...row, project: 'chromium' })).not.toBe(testKey({ ...row, project: 'firefox' }))
    expect(testKey(row)).toBe(testKey({ ...row }))
  })

  it('shows the observations of its own project, and every one when it names none', () => {
    const all = [inProject(1, 'chromium'), inProject(2, 'firefox'), obs(3, 'failed')]
    expect(observationsOf({ project: 'firefox' }, all).map((o) => o.run_id)).toEqual([2])
    expect(observationsOf({}, all)).toHaveLength(3)
  })
})

const t = (name: string, flip_rate: number, over: Partial<FlakyTest> = {}): FlakyTest => ({
  repo: 'o/r',
  workflow: 'ci',
  suite: 's',
  name,
  runs: 4,
  shas: 4,
  flips: 1,
  flip_rate,
  last_seen: '',
  last_flip: '',
  quarantined: false,
  ...over,
})

describe('flakyShares', () => {
  it('bands the tests by flip rate', () => {
    const out = flakyShares({ tests: [t('a', 0.6), t('b', 0.3), t('c', 0.05)], quarantined: [] })
    expect(out.bands.map((b) => b.value)).toEqual([1, 1, 1])
  })

  it('counts a test listed twice once and splits active from quarantined', () => {
    const held = t('a', 0.6, { quarantined: true })
    const out = flakyShares({ tests: [held, t('b', 0.1)], quarantined: [held] })
    expect(out.states.map((s) => s.value)).toEqual([1, 1])
  })
})

describe('impactOf', () => {
  describe('with failed, errored and passing runs', () => {
    it('counts the failed and errored ones out of all', () => {
      expect(impactOf([obs(1, 'failed'), obs(2, 'passed'), obs(3, 'error'), obs(4, 'skipped')])).toEqual({
        failed: 2,
        total: 4,
      })
    })
  })

  describe('without observations', () => {
    it('is zero of zero', () => {
      expect(impactOf([])).toEqual({ failed: 0, total: 0 })
    })
  })
})
