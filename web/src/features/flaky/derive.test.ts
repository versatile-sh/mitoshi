import { describe, expect, it } from 'vite-plus/test'
import { flipPct, flipTone, historyPoints } from './derive'
import type { Observation } from './types'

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
