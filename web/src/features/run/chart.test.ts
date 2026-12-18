import { describe, expect, it } from 'vite-plus/test'
import { buildChart, tickLabel, tickStep, ticks } from './chart'
import { job, view } from './testViews'

describe('ticks', () => {
  it('adapt to the span', () => {
    expect(tickStep(4)).toBe(1)
    expect(tickStep(30)).toBe(5)
    expect(tickStep(100)).toBe(15)
    expect(tickStep(400)).toBe(60)
    expect(ticks(4)).toEqual([0, 1, 2, 3, 4])
    expect(ticks(30)).toEqual([0, 5, 10, 15, 20, 25, 30])
  })
  it('labels seconds, minutes and hours', () => {
    expect(tickLabel(5)).toBe('5s')
    expect(tickLabel(60)).toBe('1m')
    expect(tickLabel(90)).toBe('1m 30s')
    expect(tickLabel(3600)).toBe('1h')
    expect(tickLabel(5400)).toBe('1h 30m')
  })
})

const owner = () => {
  const v = view(
    [
      job({
        id: 1,
        name: 'workflows',
        created_at: '2026-12-18T14:02:11Z',
        started_at: '2026-12-18T14:05:33Z',
        completed_at: '2026-12-18T14:05:37Z',
        queue_s: 202,
        duration_s: 4,
      }),
      job({
        id: 2,
        name: 'pr-body',
        conclusion: 'skipped',
        created_at: '2026-12-18T14:02:11Z',
        started_at: '2026-12-18T14:02:11Z',
        completed_at: '2026-12-18T14:02:11Z',
        queue_s: 0,
        duration_s: 0,
      }),
    ],
    'completed',
  )
  v.at = '2026-12-18T14:05:40Z'
  return v
}

describe('buildChart', () => {
  it('starts the axis at the first job start and ignores a skipped job', () => {
    const c = buildChart(owner(), 0, false)
    expect(c.span).toBe(4)
    expect(c.rows.get(1)?.runFrom).toBe(0)
    expect(c.rows.get(1)?.runTo).toBe(4)
    expect(c.rows.get(1)?.queue_s).toBe(202)
    expect(c.rows.get(2)?.kind).toBe('skipped')
    expect(c.now).toBeNull()
  })
  it('starts the axis at the first queued job when the queue is included', () => {
    const c = buildChart(owner(), 0, true)
    expect(c.span).toBe(206)
    expect(c.rows.get(1)?.queueFrom).toBe(0)
    expect(c.rows.get(1)?.queueTo).toBe(202)
    expect(c.rows.get(1)?.runFrom).toBe(202)
  })
  it('puts a still running job on the clock and marks now', () => {
    const v = view([
      job({
        id: 1,
        status: 'in_progress',
        created_at: '2026-12-18T00:00:00Z',
        started_at: '2026-12-18T00:00:10Z',
        duration_s: 20,
        progress: { level: 'estimated', pct: 50, basis: '', eta_s: 20 },
      }),
    ])
    v.at = '2026-12-18T00:00:30Z'
    const c = buildChart(v, 5, false)
    expect(c.rows.get(1)?.runTo).toBe(25)
    expect(c.rows.get(1)?.etaTo).toBe(40)
    expect(c.now).toBe(25)
    expect(c.span).toBe(40)
  })
  it('keeps a cancelled shard that ran and drops one that never started', () => {
    const v = view([
      job({ id: 1, conclusion: 'cancelled', started_at: '2026-12-18T00:00:00Z', duration_s: 60 }),
      job({ id: 2, conclusion: 'cancelled' }),
    ])
    const c = buildChart(v, 0, false)
    expect(c.rows.get(1)?.kind).toBe('ran')
    expect(c.rows.get(2)?.kind).toBe('cancelled')
  })
})
