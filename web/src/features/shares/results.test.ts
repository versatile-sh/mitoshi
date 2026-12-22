import { describe, expect, it } from 'vite-plus/test'
import { runOf } from './fixture'
import { resultSeries } from './results'

const HOUR = 3_600_000
const T0 = Date.parse('2026-01-01T00:00:00Z')
const buckets = [0, 1, 2].map((i) => ({ start: T0 + i * HOUR, end: T0 + (i + 1) * HOUR }))
const at = (h: number, over = {}) => runOf({ created_at: new Date(T0 + h * HOUR).toISOString(), ...over })

describe('resultSeries', () => {
  const series = resultSeries(
    [
      at(0),
      at(0.5, { conclusion: 'failure' }),
      at(0.9, { conclusion: 'timed_out' }),
      at(2, { conclusion: 'skipped' }),
      at(2.1, { conclusion: 'cancelled' }),
      at(5, { status: 'in_progress' }),
    ],
    buckets,
  )

  it('counts each run once, in its interval, by how it ended', () => {
    expect(series.map((s) => [s.label, s.values])).toEqual([
      ['Failed', [2, 0, 0]],
      ['Cancelled or skipped', [0, 0, 2]],
      ['Passed', [1, 0, 0]],
      ['Running', [0, 0, 1]],
    ])
  })

  it('says how many there are of each', () => {
    expect(series.map((s) => s.total)).toEqual(['2', '2', '1', '1'])
  })

  it('leaves out what no run was, but never passed and failed', () => {
    expect(resultSeries([at(1)], buckets).map((s) => s.label)).toEqual(['Failed', 'Passed'])
  })

  it('does not count a run from before the first interval or without a time', () => {
    const [failed, passed] = resultSeries([at(-1), at(1, { created_at: 'soon' })], buckets)
    expect([failed?.total, passed?.total]).toEqual(['0', '0'])
  })
})
