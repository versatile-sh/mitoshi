import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import { runAt } from '../repos/runAt.fixture'
import { summarize } from '../trends/derive'
import { durationBins, fleetBaseline } from './metrics'

const at = (ms: number) => runAt(new Date(ms).toISOString())
const took = (...seconds: number[]) => seconds.map((duration_s) => Object.assign(at(0), { duration_s }))
const spread = (n: number) => took(...Array.from({ length: n }, (_, i) => (2400 * i) / n))
const counts = (seconds: number[]) => durationBins(took(...seconds)).map((b) => b.count)

describe('overview measurements', () => {
  describe('durationBins', () => {
    it('counts a boundary in the longer span and leaves cancelled runs out', () => {
      const cancelled = { ...at(0), conclusion: 'cancelled' as const, duration_s: 90 }
      const bins = durationBins([...took(0, 59, 60, 119, 120), cancelled])
      expect(bins.map((b) => [b.from, b.to, b.count])).toEqual([
        [0, 15, 1],
        [15, 30, 0],
        [30, 45, 0],
        [45, 60, 1],
        [60, 75, 1],
        [75, 90, 0],
        [90, 105, 0],
        [105, 120, 1],
        [120, 135, 1],
      ])
    })

    it('starts near the fastest run when every run is long', () => {
      const bins = durationBins(took(1200, 1260, 1500, 1800))
      expect(bins[0]?.from).toBe(1200)
      expect(bins.at(-1)).toMatchObject({ from: 1800, to: 1920, count: 1 })
    })

    it('keeps one stuck run in an open span at the end', () => {
      const usual = Array.from({ length: 99 }, (_, i) => 60 + i)
      const bins = durationBins(took(...usual, 86_400))
      expect(bins.at(-1)).toMatchObject({ to: Infinity, count: 1 })
      expect(bins.reduce((sum, b) => sum + b.count, 0)).toBe(100)
    })

    it('draws finer spans the more runs there are', () => {
      expect(durationBins(spread(20)).length).toBeLessThanOrEqual(10)
      expect(durationBins(spread(300)).map((b) => b.to - b.from)).toEqual(Array(20).fill(120))
    })

    it('has nothing to say without a finished run', () => {
      expect(durationBins([])).toEqual([])
      expect(counts([30])).toEqual([0, 0, 0, 0, 0, 0, 1])
      expect(counts([0])).toEqual([1])
    })
  })

  it('compares complete periods without double counting the boundary', () => {
    const all = [1, 10, 11, 12, 13, 14, 20, 21, 22, 23, 24].map(at)
    const current = summarize(all.slice(-5))
    const baseline = (repos: string[], query = '') =>
      fleetBaseline(all, repos, readVariables(query), { from: 20, to: 30 }, current)
    expect(baseline(['o/a'])?.runs).toBe(5)
    expect(baseline(['o/a', 'o/b'])).toBeNull()
    expect(baseline(['o/a', 'o/b'], 'var-repo=o/a')?.runs).toBe(5)
    expect(baseline(['o/a'], 'var-workflow=other')).toBeNull()
  })
})
