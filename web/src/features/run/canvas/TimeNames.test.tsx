import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../../app/store'
import type { JobView, RunView } from '../../../model/types'
import { thingAt } from '../../context/target'
import { buildChart } from '../chart'
import { job, view } from '../testViews'
import { entriesOf, type Entry } from '../timeline'
import { planOf } from './plan'
import { isSameName, timeOf, TimeName, wordsOf, type TimeNameProps } from './TimeNames'

const NO_CACHES = { hit: 0, miss: 0, first: null, firstHit: null }

vi.mock('../../../app/config', async (original) => ({
  ...(await original<typeof import('../../../app/config')>()),
  useConfig: () => ({ mode: 'server', repos: [] }),
}))

const NO_GRAPH = { nodes: [], edges: [] }

const AT = '2026-12-18T00:01:00Z'

const reported = (...jobs: Partial<JobView>[]): RunView => ({
  ...view(jobs.map((j, i) => job({ id: i + 1, started_at: '2026-12-18T00:00:00Z', ...j }))),
  at: AT,
})

const rowsOf = (v: RunView): Entry[] =>
  entriesOf(buildChart(v, 0, false), planOf(v.jobs ?? [], NO_GRAPH).boxes, {
    groups: { open: [], shut: [] },
    steps: new Set(),
  })

const rowOf = (v: RunView): Entry => {
  const [row] = rowsOf(v)
  if (!row) throw new Error('the run has no row')
  return row
}

const props = (v: RunView, over: Partial<TimeNameProps> = {}): TimeNameProps => ({
  entry: rowOf(v),
  at: 0,
  view: v,
  caches: NO_CACHES,
  picked: false,
  wall: 0,
  stop: false,
  ...over,
})

const running = { name: 'lint', status: 'in_progress', duration_s: 60 } as const

const legs = [
  { name: 'race (1)', group: 'race', index: 1, duration_s: 70 },
  { name: 'race (2)', group: 'race', index: 2, status: 'in_progress', duration_s: 60 },
] as const

const markup = (v: RunView): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <TimeName {...props(v)} />
    </Provider>,
  )

describe('the time of a row', () => {
  it('counts on for a job that runs and stands for one that ended', () => {
    expect(timeOf(rowOf(reported(running)), 5)).toBe('1m 05s')
    expect(timeOf(rowOf(reported({ duration_s: 60 })), 5)).toBe('1m 00s')
  })

  it('is that of the longest job of a matrix, also when it is overtaken', () => {
    const row = rowOf(reported(...legs))
    expect(timeOf(row, 0)).toBe('1m 10s')
    expect(timeOf(row, 20)).toBe('1m 20s')
  })

  it('says why there is none', () => {
    const { started_at: _, ...waits } = job({ status: 'queued' })
    expect(timeOf(rowOf(view([waits])), 5)).toBe('waiting')
    expect(timeOf(rowOf(reported({ conclusion: 'skipped' })), 0)).toBe('skipped')
  })
})

describe('the words of a row', () => {
  it('leave the time out for a job that counts it beside them', () => {
    const row = rowOf(reported({ ...running, queue_s: 4 }))
    expect(wordsOf(row, NO_CACHES, null, 0).text).toBe('Running, waited 4s')
    expect(wordsOf(row, NO_CACHES, 5, 0).text).toBe('Running, ran 1m 05s · waited 4s')
  })
})

const said = (over: Partial<JobView>, why?: string): string =>
  wordsOf(rowOf(reported(over)), NO_CACHES, null, 0, why).text

describe('the words of a job that did not pass', () => {
  it('name the step it failed in', () => {
    const step = { status: 'completed', duration_s: 5, pct_of_job: 0, kind: 'test' } as const
    const step_views = [
      { ...step, number: 1, name: 'Install', conclusion: 'success' as const },
      { ...step, number: 2, name: 'Run the tests', conclusion: 'failure' as const },
    ]
    expect(said({ conclusion: 'failure', duration_s: 10, step_views })).toBe(
      'Failed in Run the tests, ran 10s',
    )
  })

  it('say once that it was skipped or cancelled, and why', () => {
    const never = { started_at: '', duration_s: 0 }
    expect(said({ ...never, conclusion: 'skipped' }, 'after lint failed')).toBe('Skipped after lint failed')
    expect(said({ ...never, conclusion: 'cancelled' })).toBe('Cancelled, before it started')
  })
})

describe('a row of the timeline', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('counts from the report to now without a new one', () => {
    vi.setSystemTime(Date.parse(AT) + 12_000)
    expect(markup(reported(running))).toMatch(/has-clock.*<em class="mono is-counting">1m 12s<\/em>/)
    expect(markup(reported({ duration_s: 60 }))).toMatch(/<em class="mono">1m 00s<\/em>/)
  })

  it('names its job for the menu of the right button, with the run it belongs to', () => {
    const v = reported({ id: 7 })
    const { repo, id, attempt } = v.run
    const [, address = ''] = markup(v).match(/data-context="([^"]+)"/) ?? []
    expect(thingAt(address.replaceAll('&amp;', '&'))).toMatchObject({
      kind: 'job',
      job: 7,
      run: { repo, id, attempt },
    })
    expect(markup(reported(...legs))).not.toContain('data-context')
  })

  it('is drawn again for a job that changed or runs, not for a new report of the others', () => {
    const v = reported({ name: 'lint' })
    const next = { ...v, at: '2026-12-18T00:02:00Z' }
    expect(isSameName(props(v), props(next))).toBe(true)
    const [done] = v.jobs ?? []
    if (!done) throw new Error('the run has no job')
    expect(isSameName(props(v), props({ ...v, jobs: [{ ...done, duration_s: 12 }] }))).toBe(false)
    const live = reported(running)
    expect(isSameName(props(live), props({ ...live, at: '2026-12-18T00:02:00Z' }))).toBe(false)
  })

  it('is drawn again when it is picked or takes the tab stop', () => {
    const v = reported({})
    expect(isSameName(props(v), props(v, { picked: true }))).toBe(false)
    expect(isSameName(props(v), props(v, { stop: true }))).toBe(false)
  })
})
