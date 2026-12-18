import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import {
  bucketRuns,
  bucketSize,
  bucketsFor,
  directionOf,
  percentile,
  summarize,
  workflowStats,
} from './derive'

const run = (over: Partial<RunSummary> & { created_at: string }): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

describe('percentile', () => {
  it.each([
    [[], 50, null],
    [[7], 95, 7],
    [[1, 2, 3, 4], 50, 2],
    [[1, 2, 3, 4], 95, 4],
    [[1, 2, 3], 50, 2],
  ])('%j at p%d is %j', (xs, p, want) => {
    expect(percentile(xs, p)).toBe(want)
  })
})

describe('bucketSize', () => {
  it.each([
    [3_600_000, 120_000],
    [6 * 3_600_000, 600_000],
    [24 * 3_600_000, 1_800_000],
    [7 * 86_400_000, 21_600_000],
    [30 * 86_400_000, 86_400_000],
  ])('span %d ms uses %d ms buckets', (span, want) => {
    expect(bucketSize(span)).toBe(want)
  })

  it('never makes more buckets than the plot can carry', () => {
    for (const span of [3_600_000, 21_600_000, 86_400_000, 604_800_000, 2_592_000_000, 7_776_000_000]) {
      expect(span / bucketSize(span)).toBeLessThanOrEqual(48)
    }
  })
})

describe('summarize', () => {
  it('is empty without runs', () => {
    expect(summarize([])).toMatchObject({ runs: 0, finished: 0, failureRate: null, p50: null, p95: null })
  })

  it('counts finished runs only for durations and the failure rate', () => {
    const s = summarize([
      run({ created_at: '2026-12-18T10:00:00Z', duration_s: 10 }),
      run({
        created_at: '2026-12-18T10:10:00Z',
        duration_s: 30,
        conclusion: 'failure',
        queue_s: 4,
        cost_usd: 0.5,
      }),
      run({ created_at: '2026-12-18T10:20:00Z', duration_s: 999, conclusion: 'cancelled' }),
      run({ created_at: '2026-12-18T10:30:00Z', status: 'in_progress', conclusion: '' }),
    ])
    expect(s).toMatchObject({
      runs: 4,
      running: 1,
      finished: 2,
      failed: 1,
      failureRate: 50,
      p50: 10,
      p95: 30,
    })
    expect(s.queueP50).toBe(4)
    expect(s.costUsd).toBe(0.5)
  })

  it('reports no cost when no run is priced', () => {
    expect(summarize([run({ created_at: '2026-12-18T10:00:00Z', cost_usd: null })]).costUsd).toBeNull()
  })
})

describe('bucketRuns', () => {
  const hour = 3_600_000

  it('is empty without runs', () => {
    expect(bucketRuns([], hour, null, null, 'UTC')).toEqual([])
  })

  it('keeps empty buckets between the first and the last run', () => {
    const buckets = bucketRuns(
      [
        run({ created_at: '2026-12-18T10:10:00Z' }),
        run({ created_at: '2026-12-18T10:20:00Z', duration_s: 30 }),
        run({ created_at: '2026-12-18T12:05:00Z', conclusion: 'failure' }),
      ],
      hour,
      null,
      null,
      'UTC',
    )
    expect(buckets.map((b) => [b.runs, b.finished, b.failed])).toEqual([
      [2, 2, 0],
      [0, 0, 0],
      [1, 1, 1],
    ])
    expect(buckets[0]?.p95).toBe(30)
    expect(buckets[1]?.p50).toBeNull()
  })

  it('covers the whole window, so a few runs sit where they happened', () => {
    const first = Date.parse('2026-12-18T10:10:00Z')
    const buckets = bucketRuns(
      [run({ created_at: '2026-12-18T10:10:00Z' })],
      hour,
      first - 5 * hour,
      first + 2 * hour,
      'UTC',
    )
    expect(buckets).toHaveLength(8)
    expect(buckets[0]?.start).toBe(Date.parse('2026-12-18T05:00:00Z'))
    expect(buckets.filter((b) => b.runs > 0).map((b) => b.start)).toEqual([
      Date.parse('2026-12-18T10:00:00Z'),
    ])
  })

  it('aligns day buckets to midnight of the display zone', () => {
    const day = 86_400_000
    const t = Date.parse('2026-12-18T12:00:00Z')
    const [utc] = bucketRuns([run({ created_at: '2026-12-18T12:00:00Z' })], day, t, t, 'UTC')
    const [tokyo] = bucketRuns([run({ created_at: '2026-12-18T12:00:00Z' })], day, t, t, 'Asia/Tokyo')
    expect(utc?.start).toBe(Date.parse('2026-12-18T00:00:00Z'))
    expect(tokyo?.start).toBe(Date.parse('2026-12-17T15:00:00Z'))
  })

  it('tells a bucket with no finished run from one that finished clean', () => {
    const [waiting, clean] = bucketRuns(
      [
        run({ created_at: '2026-12-18T10:10:00Z', status: 'in_progress', conclusion: '' }),
        run({ created_at: '2026-12-18T11:10:00Z' }),
      ],
      hour,
      null,
      null,
      'UTC',
    )
    expect(waiting?.finished).toBe(0)
    expect(waiting?.failed).toBe(0)
    expect(clean?.finished).toBe(1)
  })
})

const at = (m: number, d: number) => run({ created_at: `2026-12-18T10:0${m}:00Z`, duration_s: d })

describe('workflowStats', () => {
  it('ranks workflows by median duration', () => {
    const stats = workflowStats([
      run({ created_at: '2026-12-18T10:00:00Z', workflow: 'fast', duration_s: 5 }),
      run({ created_at: '2026-12-18T10:00:00Z', workflow: 'slow', duration_s: 50 }),
    ])
    expect(stats.map((s) => s.workflow)).toEqual(['slow', 'fast'])
  })

  it('reads the move of the median between the older and the newer half', () => {
    const [slower] = workflowStats([at(1, 10), at(2, 10), at(3, 20), at(4, 20)])
    expect(slower?.trendPct).toBe(100)
    const [few] = workflowStats([at(1, 10), at(2, 20)])
    expect(few?.trendPct).toBeNull()
  })
})

describe('directionOf', () => {
  it.each([
    [null, 'flat'],
    [4, 'flat'],
    [-9.9, 'flat'],
    [10, 'up'],
    [-35, 'down'],
  ] as const)('%j is %s', (pct, want) => {
    expect(directionOf(pct)).toBe(want)
  })
})

describe('bucketsFor', () => {
  const runs = [
    run({ created_at: '2026-12-18T10:10:00Z' }),
    run({ created_at: '2026-12-18T10:50:00Z', conclusion: 'failure' }),
  ]

  it('follows the runs themselves when the data is not live', () => {
    const { buckets, sizeMs } = bucketsFor(
      runs,
      { kind: 'preset', preset: '24h' },
      false,
      Date.parse('2026-12-20T00:00:00Z'),
      false,
      'UTC',
    )
    expect(sizeMs).toBe(120_000)
    expect(buckets.reduce((n, b) => n + b.runs, 0)).toBe(2)
  })

  it('covers the whole selected window up to now when live', () => {
    const now = Date.parse('2026-12-18T12:00:00Z')
    const { buckets, sizeMs, from, to } = bucketsFor(
      runs,
      { kind: 'preset', preset: '24h' },
      true,
      now,
      false,
      'UTC',
    )
    expect(sizeMs).toBe(1_800_000)
    expect(from).toBeLessThanOrEqual(now - 24 * 3_600_000)
    expect(to).toBeGreaterThanOrEqual(now)
    expect(buckets).toHaveLength(49)
    expect(buckets.reduce((n, b) => n + b.runs, 0)).toBe(2)
  })

  it('starts at the oldest run when the server cut the run list', () => {
    const now = Date.parse('2026-12-18T12:00:00Z')
    const { buckets } = bucketsFor(runs, { kind: 'preset', preset: '7d' }, true, now, true, 'UTC')
    expect(buckets[0]?.start).toBeGreaterThanOrEqual(Date.parse('2026-12-18T09:00:00Z'))
  })

  it('always has enough buckets for a handful of runs', () => {
    const now = Date.parse('2026-12-18T12:00:00Z')
    for (const preset of ['1h', '6h', '24h', '7d', '30d'] as const) {
      const { buckets } = bucketsFor(runs, { kind: 'preset', preset }, true, now, false, 'UTC')
      expect(buckets.length).toBeGreaterThanOrEqual(20)
      expect(buckets.length).toBeLessThanOrEqual(50)
    }
  })
})
