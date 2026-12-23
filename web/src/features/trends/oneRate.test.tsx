import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunSummary } from '../../model/types'
import { FailuresOf } from '../board/panels/Failures'
import { Figures as Failures } from '../failures/FleetFailuresPage'
import { noFailureOf } from '../failures/noFailure'
import { slowestWorkflows } from '../fleet/derive'
import { workflowRows } from '../workflows/derive'
import { CiStats } from './CiStats'
import { bucketsFor, summarize } from './derive'
import { durationLines } from './durations'
import { readFleetTrends } from './fleet'
import { Figures as Trends } from './FleetTrendsPage'
import { TrendTiles } from './TrendTiles'

vi.stubGlobal('location', { pathname: '/', search: '' })

const NOW = Date.parse('2026-12-20T12:00:00Z')

const some = (n: number, over: Partial<RunSummary>): RunSummary[] =>
  Array.from({ length: n }, (_, i) => ({
    provider: 'github',
    repo: 'o/a',
    id: i + 1,
    attempt: 1,
    workflow: 'ci',
    event: 'push',
    branch: 'main',
    status: 'completed',
    conclusion: 'success',
    created_at: new Date(NOW - i * 60_000).toISOString(),
    duration_s: 60,
    jobs_done: 1,
    jobs_total: 1,
    findings: 0,
    ...over,
  }))

const runs = [
  ...some(13, {}),
  ...some(20, { conclusion: 'failure' }),
  ...some(6, { conclusion: 'timed_out' }),
  ...some(21, { conclusion: 'cancelled' }),
  ...some(4, { conclusion: 'skipped' }),
  ...some(2, { status: 'in_progress', conclusion: '' }),
]

const texts = (node: ReactNode): string =>
  renderToStaticMarkup(<Provider store={createStore()}>{node}</Provider>)
    .replaceAll(/<[^>]+>/g, ' ')
    .replaceAll(/\s+(%|\s)/g, '$1')

const why = { isLoading: false, isError: false, error: undefined, refetch: () => undefined }

const onDashboard = (panel: string, of: RunSummary[]): string =>
  texts(<FailuresOf panel={panel} failures={{ runs: of, rows: [], reading: 0, why }} loading={false} />)

const server = (success: number, failure: number, cancelled: number) => ({
  runs: success + failure + cancelled,
  success,
  failure,
  cancelled,
  success_pct: Math.round((1000 * success) / (success + failure)) / 10,
})

describe('the failure rate and the success rate of the same runs', () => {
  it('are one answer on every page, over the runs that passed or failed', () => {
    const tiles = texts(
      <TrendTiles
        runs={runs}
        summary={summarize(runs)}
        previous={null}
        frame={bucketsFor(runs, { kind: 'preset', preset: '7d' }, false, NOW)}
      />,
    )
    expect(tiles).toContain('66.7%')
    expect(tiles).toContain('26 of 39 runs')

    const failures = texts(<Failures runs={runs} rows={[]} loading={false} />)
    expect(failures).toContain('66.7% of 39 runs')
    expect(onDashboard('failures-count', runs)).toContain('66.7% of 39 runs')

    const branch = texts(<CiStats runs={runs} loading={false} idPrefix="x" />)
    expect(branch).toContain('33.3%')
    expect(branch).toContain('13 of 39 runs')

    const trends = texts(
      <Trends
        first={false}
        data={readFleetTrends({ totals: { now: server(13, 26, 21), before: server(9, 1, 40) } })}
      />,
    )
    expect(trends).toContain('33.3%')
    expect(trends).toContain('13 of 39 runs, 90.0% before')

    expect(workflowRows(undefined, runs, runs)[0]?.passRate).toBeCloseTo(33.33, 2)
  })

  it('leave out what was cancelled or skipped also in the sentence that none failed', () => {
    const clean = [
      ...some(13, {}),
      ...some(21, { conclusion: 'cancelled' }),
      ...some(4, { conclusion: 'skipped' }),
    ]
    expect(noFailureOf(clean, 'o/a').why).toBe('13 runs passed in the range, and none failed.')
  })

  it('says that nothing passed or failed instead of a rate of zero', () => {
    const cancelled = some(3, { conclusion: 'cancelled' })
    expect(noFailureOf(cancelled, 'o/a').title).toBe('No run passed or failed in this range')
    expect(texts(<Failures runs={cancelled} rows={[]} loading={false} />)).toContain(
      'No run passed or failed',
    )
    expect(onDashboard('failures-causes', cancelled)).toContain('No run passed or failed in this range')
  })

  it('counts the same runs in words, where none failed', () => {
    const passed = [...some(13, {}), ...some(21, { conclusion: 'cancelled' })]
    expect(onDashboard('failures-causes', passed)).toContain(
      '13 runs passed in the range, and none failed.',
    )
  })
})

const frameOf = (of: RunSummary[]) => bucketsFor(of, { kind: 'preset', preset: '7d' }, false, NOW)
const tilesOf = (of: RunSummary[]): string =>
  texts(<TrendTiles runs={of} summary={summarize(of)} previous={null} frame={frameOf(of)} />)

describe('the usual duration of the same runs', () => {
  const mixed = [
    ...some(3, { duration_s: 600 }),
    ...some(4, { conclusion: 'failure', duration_s: 90 }),
    ...some(9, { conclusion: 'cancelled', duration_s: 5 }),
    ...some(8, { attempt: 2, duration_s: 7 }),
  ]

  it('is one figure on every page: the middle one of those that passed or failed at their first attempt', () => {
    expect(summarize(mixed).p50).toBe(90)
    expect(slowestWorkflows(mixed, 1)[0]?.p50_s).toBe(90)
    expect(workflowRows(undefined, mixed, mixed)[0]?.medianS).toBe(90)
    expect(durationLines(mixed, frameOf(mixed).buckets).own[0]?.usual).toBe(90)
    expect(tilesOf(mixed)).toContain('Slowest 5%: 10m 00s · 7 runs')
  })

  it('says why there is none instead of a time that nobody waits for', () => {
    expect(tilesOf(some(2, { attempt: 2 }))).toContain('Every run was started again')
    expect(tilesOf(some(2, { conclusion: 'cancelled' }))).toContain('No run passed or failed')
    const again = { ...server(3, 4, 0), p50_s: null, p95_s: null }
    const trends = texts(
      <Trends first={false} data={readFleetTrends({ totals: { now: again, before: null } })} />,
    )
    expect(trends).toMatch(/Usual duration.*n\/a.*Every run was started again/)
  })
})
