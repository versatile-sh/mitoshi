import { describe, expect, it } from 'vite-plus/test'
import { totals, trendDay } from './testData'
import { axisOf, DAY_MS, frameOf, HOUR_MS, rateSeries, runSeries, testSeries, timeSeries } from './trend'
import type { TrendDay } from './types'

const day = (n: number, over: Partial<TrendDay> = {}): TrendDay =>
  trendDay({ day: `2026-12-${n}`, at: `2026-12-${n}T00:00:00Z`, ...over })

const at = (n: number): number => Date.parse(`2026-12-${n}T00:00:00Z`)

const frame = (days: readonly TrendDay[]) => {
  const out = frameOf(days, DAY_MS, { from: at(14), to: at(18) })
  if (!out) throw new Error('no frame')
  return out
}

describe('the axis of the results over time', () => {
  it('has one place for every day of the range, also for the days without a run', () => {
    const { axis, points } = frame([day(15), day(17)])
    expect(axis).toEqual({ from: at(14), to: at(18) })
    expect(points.map((d) => d?.day ?? null)).toEqual([null, '2026-12-15', null, '2026-12-17'])
  })

  it('is the dates of the results when all of them are older than the range', () => {
    const older = frameOf([day(10), day(12)], DAY_MS, { from: at(20), to: at(22) })
    expect(older?.axis).toEqual({ from: at(10), to: at(13) })
    expect(older?.points).toHaveLength(3)
  })

  it('goes by the hour when the server counted by the hour', () => {
    const noon = trendDay({ at: '2026-12-18T12:00:00Z' })
    const hours = frameOf([noon], HOUR_MS, { from: at(18), to: at(19) })
    expect(hours?.points).toHaveLength(24)
    expect(hours?.points[12]).toBe(noon)
  })

  it('is not there without a result', () => {
    expect(frameOf([], DAY_MS, { from: at(14), to: at(18) })).toBeNull()
  })

  it('ends now, or where the chosen dates end', () => {
    expect(axisOf({ kind: 'preset', preset: '7d' }, at(18))).toEqual({ from: at(11), to: at(18) })
    const dates = { from: '2026-12-10T00:00:00Z', to: '2026-12-11T00:00:00Z' }
    expect(axisOf({ kind: 'custom', ...dates }, at(18))).toEqual({ from: at(10), to: at(11) })
  })
})

describe('the series of the results over time', () => {
  it('split the runs in those with a failed test and the clean ones', () => {
    const [failed, clean] = runSeries(frame([day(15, { runs: 5, failed_runs: 2 })]))
    expect([failed?.values[1], clean?.values[1]]).toEqual([2, 3])
    expect(failed?.values[0]).toBeNull()
  })

  it('leave out a result that no run had or could tell, and never a zero in its place', () => {
    const some = totals({ tests: 9, passed: 8, skipped: 1, flaky: null, not_run: 0 })
    expect(testSeries(frame([day(15, { totals: some })])).map((s) => s.key)).toEqual([
      'failed',
      'skipped',
      'passed',
    ])
  })

  it('give times in seconds with the way up to the slowest 5% as a band', () => {
    const { series, band } = timeSeries(frame([day(15, { p50_ms: 1500, p95_ms: 4000 }), day(16)]))
    expect(series[0]?.values.slice(1, 3)).toEqual([1.5, null])
    expect([band.low[1], band.high[1], band.high[2]]).toEqual([1.5, 4, null])
  })

  it('give rates in percent, and no flaky line when no report tells a retry', () => {
    const blind = rateSeries(frame([day(15, { pass_rate: 0.75 })]))
    expect(blind.map((s) => [s.key, s.values[1]])).toEqual([['failing', 25]])
    const told = rateSeries(frame([day(15, { pass_rate: 1, flaky_rate: 0.5 })]))
    expect(told.map((s) => [s.key, s.values[1]])).toEqual([
      ['failing', 0],
      ['flaky', 50],
    ])
  })
})
