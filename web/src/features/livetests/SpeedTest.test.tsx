import { describe, expect, it } from 'vite-plus/test'
import demoProfile from '../../../public/demo/tests/profile.json'
import demoHistory from '../../../public/demo/tests/history/TestSchedulerFanout.json'
import { runName } from '../e2e/PastStrip'
import { slowerBy } from './derive'
import { resultsOf } from './SpeedTest'
import { readHistory, readProfile } from './types'

describe('resultsOf', () => {
  it('has the newest run first, with its result and its time', () => {
    const points = readHistory(demoHistory)
    const results = resultsOf(points)
    expect(results).toHaveLength(points.length)
    expect(results[0]?.at).toBe(points.at(-1)?.at)
    expect(results[0]?.duration_ms).toBe((points.at(-1)?.duration_s ?? 0) * 1000)
    expect(results.filter((r) => r.outcome === 'failed')).toHaveLength(
      points.filter((p) => p.outcome === 'fail').length,
    )
  })

  it('calls a run by its workflow and number, and by its id only when the server keeps it no more', () => {
    const [kept, gone] = resultsOf(
      readHistory([
        { run_id: 51, attempt: 1, duration_s: 1, outcome: 'pass', at: '2026-12-01T10:00:00Z' },
        {
          run_id: 52,
          attempt: 1,
          run_number: 812,
          workflow: 'ci',
          branch: 'main',
          sha: 'a1b2c3d4e5',
          duration_s: 1,
          outcome: 'pass',
          at: '2026-12-02T10:00:00Z',
        },
      ]),
    )
    expect(kept && runName(kept)).toBe('ci #812')
    expect(gone && runName(gone)).toBe('id 51')
  })
})

describe('the sample of the page', () => {
  const profile = readProfile(demoProfile)

  it('has the newest time of a test in its history too', () => {
    const row = profile.slowest.find((r) => r.name === 'TestSchedulerFanout')
    expect(row?.latest_s).toBe(readHistory(demoHistory).at(-1)?.duration_s)
  })

  it('holds a change as a share, the most seconds first', () => {
    expect(profile.regressions.every((r) => r.regression_pct >= 0.5 && r.regression_pct < 5)).toBe(true)
    expect(profile.regressions.map(slowerBy)).toEqual(
      profile.regressions.map(slowerBy).toSorted((a, b) => b - a),
    )
  })
})
