import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { api } from '../../api/api'
import { createStore } from '../../app/store'
import type { RunView, Trend } from '../../model/types'
import { RunStats } from './RunStats'
import { job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const earlier = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    run_id: 100 + i,
    created_at: `2026-12-1${i}T00:00:00Z`,
    duration_s: 300 + i,
    conclusion: 'success',
  }))

const tile = (over: Partial<RunView>, past?: number): string => {
  const store = createStore()
  if (past !== undefined)
    store.dispatch(
      api.util.upsertQueryEntries([
        { endpointName: 'trends', arg: { repo: 'o/r', workflow: 'ci' }, value: earlier(past) },
      ]),
    )
  const all = renderToStaticMarkup(
    <Provider store={store}>
      <RunStats view={{ ...view([job({})], 'completed'), ...over }} drift={0} />
    </Provider>,
  )
  return /<section id="stat-wall"[^]*?<\/section>/.exec(all)?.[0] ?? ''
}

const trend = (over: Partial<Trend>): Trend => ({
  n: 10,
  p50_s: 600,
  p90_s: 700,
  delta_s: 0,
  delta_pct: 0,
  verdict: 'same',
  ...over,
})

describe('the wall time of a run', () => {
  describe('when earlier runs of its branch passed', () => {
    it('names their median, and the difference only when there is a verdict', () => {
      expect(tile({ trend: trend({}) })).toContain('median of 10 earlier runs: 10m 00s')
      expect(tile({ trend: trend({ n: 1, verdict: 'unknown', delta_pct: 40 }) })).toContain(
        'median of 1 earlier run: 10m 00s',
      )
      expect(tile({ trend: trend({ verdict: 'unknown', delta_pct: 40 }) })).not.toContain('stat-delta')
      expect(tile({ trend: trend({ verdict: 'worse', delta_pct: 40, delta_s: 60 }) })).toContain('stat-delta')
    })
  })

  describe('when no run of its branch passed before', () => {
    it('says so', () => {
      expect(tile({ trend: trend({ n: 0, verdict: 'unknown' }) })).toContain(
        'no earlier green run on this branch',
      )
    })
  })

  describe('while the run is going', () => {
    it('says that the figure still grows', () => {
      expect(tile(view([job({})]))).toContain('so far')
    })
  })

  it('has the room of its curve before the earlier runs are read, so nothing moves when they arrive', () => {
    expect(tile({})).toContain('class="spark is-quiet"')
    expect(tile({}, 1)).toContain('class="spark is-quiet"')
    expect(tile({}, 5)).not.toContain('is-quiet')
    expect(tile({}, 5)).toContain('Wall time of 5 earlier runs of this workflow and of this run')
  })
})
