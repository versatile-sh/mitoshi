import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RepoCardData } from '../overview/types'
import type { HistoryWindow, RepoHistory } from './history'
import { knownRepos, RunsOverTime, SlowAndFragile } from './RepoCharts'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))
vi.stubGlobal('location', { hash: '#/repos', search: '' })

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

const both = (cards: RepoCardData[]): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunsOverTime cards={cards} window={days} loading={false} room />
      <SlowAndFragile cards={cards} window={days} loading={false} room />
    </Provider>,
  )

describe('the charts of the repositories page', () => {
  it('count only the repositories that finished something', () => {
    const known = knownRepos([card('a/one'), blank('a/two')])
    expect(known.map((k) => [k.card.repo, k.finished, k.failed])).toEqual([['a/one', 5, 1]])
  })

  it('compare the repositories from three on, and follow the duration of one or two', () => {
    const cards = ['a/one', 'a/two', 'a/three'].map((r) => card(r))
    expect(both(cards)).toContain('Slow and fragile')
    expect(both(cards.slice(0, 2))).toContain('Duration over time')
  })

  it('say when a repository ran more than is held', () => {
    expect(both([card('a/one', { from: 1 })])).toContain('1 repository ran more than Mitoshi keeps')
    expect(both([card('a/one')])).not.toContain('Mitoshi keeps')
  })

  it('say so when nothing finished', () => {
    expect(both([blank('a/one')])).toContain('No finished run to draw')
  })
})
