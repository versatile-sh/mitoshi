import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import { runAt } from '../repos/runAt.fixture'
import { summarize } from '../trends/derive'
import { durationBands, fleetBaseline } from './metrics'

const at = (ms: number) => runAt(new Date(ms).toISOString())

describe('overview measurements', () => {
  it('assigns boundary durations once and excludes cancelled runs', () => {
    const runs = [0, 59, 60, 300, 900, 1800].map((duration_s) => Object.assign(at(0), { duration_s }))
    const bands = durationBands([...runs, { ...at(0), conclusion: 'cancelled' }])
    expect(bands.map((b) => b.count)).toEqual([2, 1, 1, 1, 1])
    expect(bands.reduce((sum, b) => sum + b.share, 0)).toBeCloseTo(100)
    expect(durationBands([]).every((b) => b.share === 0)).toBe(true)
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
