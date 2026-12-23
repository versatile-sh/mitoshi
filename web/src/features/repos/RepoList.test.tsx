import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { FIRST_ROWS } from '../../lib/firstRows'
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
  })

  it('draws the first rows of a thousand at once and keeps the room of the others', () => {
    for (const room of [true, false]) {
      const html = list({ cards: many(1000), room })
      expect(rows(html)).toBe(FIRST_ROWS)
      expect(html).toContain(`calc(${300 - FIRST_ROWS} * var(--row))`)
      expect(html).toContain('The first 300 of 1,000 are shown')
    }
  })

  it('draws a fleet that fits without a word about its length', () => {
    expect(list({ cards: many(300) })).not.toContain('are shown')
  })

  it('counts what a filter leaves only while one is on, in a room that is there before', () => {
    const cards = many(1200)
    expect(list({ cards })).toMatch(/is-reserved[^>]*>1,200 of 1,200</)
    const found = list({ cards, listed: cards.slice(0, 2), filter: { search: 'service' } })
    expect(found).toContain('>2 of 1,200<')
    expect(found).not.toContain('is-reserved')
  })

  it('shows in its control what the tile of the slower ones picked', () => {
    const cards = many(2)
    expect(list({ cards, filter: { slower: true } })).toContain('Getting slower')
    expect(list({ cards })).not.toContain('Getting slower')
  })

  it('says which of the three empty lists it is', () => {
    expect(list({ cards: many(3), listed: [], filter: { search: 'zzz' } })).toContain(
      'No repository matches<',
    )
    expect(list({ cards: [], followed: 4 })).toContain('No repository matches the Repository filter')
    expect(list({ cards: [], followed: 0 })).toContain('Follow')
  })
})
