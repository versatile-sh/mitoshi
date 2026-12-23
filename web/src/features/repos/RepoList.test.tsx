import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RepoCardData } from '../overview/types'
import { noRepoFilter, WORST_FIRST, type RepoFilter } from './fleetRepos'
import { RepoList } from './RepoList'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))
vi.stubGlobal('location', { pathname: '/repos', search: '' })

const card = (repo: string): RepoCardData => ({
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

const many = (n: number): RepoCardData[] => Array.from({ length: n }, (_, i) => card(`acme/service-${i}`))

type Shown = {
  cards: RepoCardData[]
  listed?: RepoCardData[]
  filter?: Partial<RepoFilter>
  room?: boolean
  followed?: number
}

const list = ({ cards, listed = cards, filter = {}, room = true, followed = cards.length }: Shown): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RepoList
        followed={followed}
        cards={cards}
        listed={listed}
        window={undefined}
        filter={{ ...noRepoFilter, sort: WORST_FIRST, ...filter }}
        loading={false}
        room={room}
        onFilter={() => {}}
      />
    </Provider>,
  )

const rows = (html: string): number => html.split('rl-repo row-link').length - 1

describe('RepoList', () => {
  it('shows one repository as well as nine', () => {
    expect(rows(list({ cards: many(1) }))).toBe(1)
    expect(rows(list({ cards: many(9) }))).toBe(9)
    expect(list({ cards: many(9) })).not.toContain('shown')
  })

  it('shows the first hundred of three hundred and says so', () => {
    const html = list({ cards: many(300) })
    expect(rows(html)).toBe(100)
    expect(html).toContain('Show 100 more')
    expect(html).toContain('100 of 300 shown')
  })

  it('keeps a page without a scroll of its own short', () => {
    expect(rows(list({ cards: many(300), room: false }))).toBe(20)
  })

  it('counts what a filter leaves only while one is on', () => {
    const cards = many(9)
    expect(list({ cards })).not.toContain('of 9')
    expect(list({ cards, listed: cards.slice(0, 2), filter: { search: 'service' } })).toContain('2 of 9')
  })

  it('shows the filter no control shows as something to take off', () => {
    const cards = many(2)
    expect(list({ cards, filter: { slower: true } })).toContain('Show every repository')
    expect(list({ cards })).not.toContain('Show every repository')
  })

  it('says which of the three empty lists it is', () => {
    expect(list({ cards: many(3), listed: [], filter: { search: 'zzz' } })).toContain(
      'No repository matches<',
    )
    expect(list({ cards: [], followed: 4 })).toContain('No repository matches the Repository filter')
    expect(list({ cards: [], followed: 0 })).toContain('Follow')
  })
})
