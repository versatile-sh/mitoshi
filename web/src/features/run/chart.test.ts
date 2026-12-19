import { describe, expect, it } from 'vite-plus/test'
import { tickLabel } from '../../lib/chart/tickLabel'
import { buildChart, groupSpan, orderedLanes, readout, tickStep, ticks } from './chart'
import { lanes } from './derive'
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

const step = (n: number, duration_s: number, extra: Record<string, unknown> = {}) =>
  Object.assign(
    {
      number: n,
      name: `step ${n}`,
      status: 'completed' as const,
      duration_s,
      pct_of_job: 0,
      kind: 'build' as const,
    },
    extra,
  )

describe('step bars', () => {
  it('lays steps end to end from the job start when they carry no timestamps', () => {
    const v = view([
      job({
        id: 1,
        started_at: '2026-12-18T00:00:10Z',
        duration_s: 9,
        step_views: [step(1, 4), step(2, 0), step(3, 5)],
      }),
    ])
    v.at = '2026-12-18T00:01:00Z'
    const c = buildChart(v, 0, false)
    const bars = c.rows.get(1)?.steps ?? []
    expect(bars.map((b) => [b.number, b.from, b.to])).toEqual([
      [1, 0, 4],
      [3, 4, 9],
    ])
  })

  it('uses a recorded start and keeps a running step on the clock', () => {
    const v = view([
      job({
        id: 1,
        status: 'in_progress',
        started_at: '2026-12-18T00:00:10Z',
        duration_s: 20,
        step_views: [
          step(1, 6, { started_at: '2026-12-18T00:00:12Z' }),
          step(2, 3, { status: 'in_progress' }),
        ],
      }),
    ])
    v.at = '2026-12-18T00:00:30Z'
    const bars = buildChart(v, 2, false).rows.get(1)?.steps ?? []
    expect(bars[0]).toMatchObject({ from: 2, to: 8 })
    expect(bars[1]).toMatchObject({ from: 8, to: 13 })
  })

  it('draws no steps for a job that did not run', () => {
    const c = buildChart(view([job({ id: 1, conclusion: 'skipped', step_views: [step(1, 4)] })]), 0, false)
    expect(c.rows.get(1)?.steps).toEqual([])
  })
})

describe('critical path', () => {
  it('flags the chart and the row of a critical job', () => {
    const v = view([
      job({ id: 1, critical: true, started_at: '2026-12-18T00:00:00Z' }),
      job({ id: 2, started_at: '2026-12-18T00:00:00Z' }),
    ])
    const c = buildChart(v, 0, false)
    expect(c.critical).toBe(true)
    expect(c.rows.get(1)?.critical).toBe(true)
    expect(c.rows.get(2)?.critical).toBe(false)
  })

  it('is off when no job is critical', () => {
    const v = view([job({ id: 1, started_at: '2026-12-18T00:00:00Z' })])
    expect(buildChart(v, 0, false).critical).toBe(false)
  })
})

describe('orderedLanes', () => {
  it('sorts lanes by their first start and keeps a matrix together', () => {
    const v = view([
      job({ id: 1, name: 'late', started_at: '2026-12-18T00:00:50Z' }),
      job({ id: 2, name: 's1', group: 'race', index: 1, started_at: '2026-12-18T00:00:20Z' }),
      job({ id: 3, name: 's2', group: 'race', index: 2, started_at: '2026-12-18T00:00:05Z' }),
      job({ id: 4, name: 'first', started_at: '2026-12-18T00:00:00Z' }),
    ])
    const c = buildChart(v, 0, false)
    expect(orderedLanes(c, lanes(v)).map((l) => l.label)).toEqual(['first', 'race', 'late'])
  })

  it('puts jobs that never started after the ones that did', () => {
    const v = view([
      job({ id: 1, name: 'waiting', status: 'queued' }),
      job({ id: 2, name: 'skipped', conclusion: 'skipped' }),
      job({ id: 3, name: 'ran', started_at: '2026-12-18T00:00:30Z' }),
    ])
    const c = buildChart(v, 0, false)
    expect(orderedLanes(c, lanes(v)).map((l) => l.label)).toEqual(['ran', 'waiting', 'skipped'])
  })

  it('keeps the workflow order for jobs that start together', () => {
    const v = view([
      job({ id: 1, name: 'a', started_at: '2026-12-18T00:00:00Z' }),
      job({ id: 2, name: 'b', started_at: '2026-12-18T00:00:00Z' }),
    ])
    const c = buildChart(v, 0, false)
    expect(orderedLanes(c, lanes(v)).map((l) => l.label)).toEqual(['a', 'b'])
  })
})

describe('groupSpan', () => {
  it('covers the first shard start to the last shard end', () => {
    const v = view([
      job({ id: 2, group: 'race', index: 1, started_at: '2026-12-18T00:00:10Z', duration_s: 10 }),
      job({
        id: 3,
        group: 'race',
        index: 2,
        started_at: '2026-12-18T00:00:15Z',
        duration_s: 30,
        critical: true,
      }),
    ])
    v.at = '2026-12-18T00:02:00Z'
    const c = buildChart(v, 0, false)
    const lane = lanes(v)[0]
    expect(lane && groupSpan(c, lane)).toMatchObject({ from: 0, to: 35, critical: true })
  })

  it('is null when no shard ran', () => {
    const v = view([job({ id: 2, group: 'race', index: 1, conclusion: 'skipped' })])
    const lane = lanes(v)[0]
    expect(lane && groupSpan(buildChart(v, 0, false), lane)).toBeNull()
  })
})

describe('readout', () => {
  it('says how long a job ran, waited and what share of the run it was', () => {
    const v = view(
      [job({ id: 1, started_at: '2026-12-18T00:00:00Z', duration_s: 30, queue_s: 8 })],
      'completed',
    )
    v.at = '2026-12-18T00:01:00Z'
    const row = buildChart(v, 0, false).rows.get(1)
    expect(row && readout(row, 0, 60)).toBe('ran 30s · queued 8s · 50% of run')
  })

  it('names the reason when a job drew no bar', () => {
    const v = view([
      job({ id: 1, conclusion: 'skipped' }),
      job({ id: 2, status: 'queued', queue_s: 12 }),
      job({ id: 3, conclusion: 'cancelled' }),
    ])
    const rows = buildChart(v, 0, false).rows
    const say = (id: number): string | undefined => {
      const row = rows.get(id)
      return row && readout(row, 0, 60)
    }
    expect(say(1)).toBe('skipped')
    expect(say(2)).toBe('waiting 12s for a runner')
    expect(say(3)).toBe('cancelled before it started')
  })
})
