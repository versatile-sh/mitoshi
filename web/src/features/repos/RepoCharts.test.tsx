import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { IdleScope } from '../fleet/firstRead'
import type { RepoCardData } from '../overview/types'
import type { HistoryWindow, RepoHistory } from './history'
import { drawnRepos, knownRepos, SlowAndFragile } from './RepoCharts'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))
vi.stubGlobal('location', { pathname: '/repos', search: '' })

const days: HistoryWindow = { since: '2026-12-15T00:00:00Z', slot_s: 86_400, slots: 2 }

const blank = (repo: string): RepoCardData => ({
  repo,
  provider: 'github',
  default_branch: 'main',
  health: 'ok',
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
})

const card = (repo: string, over: Partial<RepoHistory> = {}): RepoCardData => ({
  ...blank(repo),
  history: {
    finished: [2, 3],
    failed: [1, 0],
    p50_s: [60, 90],
    main: { workflow: 'ci', runs: 5, p50_s: 70 },
    ...over,
  },
})

const chart = (cards: RepoCardData[], idle: string[] | null = null): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <IdleScope value={idle}>
        <SlowAndFragile cards={cards} window={days} loading={false} />
      </IdleScope>
    </Provider>,
  )

describe('the chart of the repositories', () => {
  it('counts only the repositories that finished something', () => {
    const known = knownRepos([card('a/one'), blank('a/two')])
    expect(known.map((k) => [k.card.repo, k.finished, k.failed])).toEqual([['a/one', 5, 1]])
  })

  it('compares the repositories from three on, and follows the duration of one or two', () => {
    const cards = ['a/one', 'a/two', 'a/three'].map((r) => card(r))
    expect(chart(cards)).toContain('Slow and fragile')
    expect(chart(cards.slice(0, 2))).toContain('Duration over time')
  })

  it('draws every repository of a small fleet, and of a large one those that are slow and fragile the most', () => {
    const fleet = Array.from({ length: 1000 }, (_, i) =>
      card(`a/r${i}`, {
        failed: [i < 20 ? 2 : 0, 0],
        main: { workflow: 'ci', runs: 5, p50_s: i < 10 ? 900 : 60 + i },
      }),
    )
    const drawn = drawnRepos(knownRepos(fleet))
    expect(drawn).toHaveLength(60)
    expect(drawn.slice(0, 10).map((k) => k.card.repo)).toEqual(
      Array.from({ length: 10 }, (_, i) => `a/r${i}`),
    )
    expect(drawnRepos(knownRepos(fleet.slice(0, 60)))).toHaveLength(60)
    expect(chart(fleet)).toContain('60 of 1000')
  })

  it('says so when nothing finished', () => {
    expect(chart([blank('a/one')])).toContain('No finished run to draw')
  })

  it('asks for a longer time only where a workflow ever ran', () => {
    expect(chart([blank('a/one')])).toContain('Choose a longer one above.')
    expect(chart([blank('a/one')], ['a/one'])).toContain('Nothing has run yet.')
  })
})
