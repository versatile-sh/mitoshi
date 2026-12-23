import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vite-plus/test'
import { drawn } from '../../testing/samples'
import { PrsBody, PrsControls, panelMeta } from './PrsTab'
import { joinPages } from './derive'
import { LATEST_FIRST } from './list'
import type { PrSummary } from './types'

vi.stubGlobal('location', { pathname: '/r/o/r', search: '' })

const pr = (number: number): PrSummary => ({
  repo: 'o/r',
  number,
  title: `change ${number}`,
  author: 'amy',
  branch: 'b',
  base: 'main',
  state: 'merged',
  draft: false,
  url: '',
  updated_at: '2026-12-18T10:00:00Z',
  head_sha: '',
  checks: {
    total: 0,
    success: 0,
    failure: 0,
    running: 0,
    queued: 0,
    skipped: 0,
    cancelled: 0,
    state: 'neutral',
    required_failing: [],
  },
})

const render = (part: ReactNode): string => drawn(part, '/r/o/r/prs')

const props = (over: Partial<Parameters<typeof PrsBody>[0]>): Parameters<typeof PrsBody>[0] => ({
  repo: 'o/r',
  view: 'closed',
  onView: () => {},
  prs: Array.from({ length: 100 }, (_, i) => pr(188 - i)),
  counts: { open: 0, closed: 188, all: 188 },
  hasMore: true,
  loadingMore: false,
  moreFailed: false,
  onLoadMore: () => {},
  filter: { search: '', sort: LATEST_FIRST },
  onFilter: () => {},
  isComing: false,
  failed: null,
  stale: false,
  onRetry: () => {},
  ...over,
})

describe('PrsControls', () => {
  it('shows the real totals in the segments', () => {
    const html = render(<PrsControls {...props({})} />)
    expect(html).toContain('Open 0')
    expect(html).toContain('Closed 188')
    expect(html).toContain('All 188')
  })

  it('names the loaded rows a search covers', () => {
    expect(render(<PrsControls {...props({})} />)).toContain('Search 100 loaded')
  })

  it('keeps the segments plain while the totals are unknown', () => {
    const html = render(<PrsControls {...props({ counts: undefined })} />)
    expect(html).toContain('>Closed<')
    expect(html).not.toContain('Closed 188')
  })
})

describe('panelMeta', () => {
  it('says how many of the total are loaded', () => {
    expect(panelMeta(props({}))).toBe('100 most recent of 188')
  })

  it('counts a search against the loaded rows only', () => {
    expect(panelMeta(props({ filter: { search: 'change 188', sort: LATEST_FIRST } }))).toBe('1 of 100 loaded')
  })

  it('says nothing once every row is loaded, because the segments hold the count', () => {
    const prs = Array.from({ length: 188 }, (_, i) => pr(188 - i))
    expect(panelMeta(props({ prs, hasMore: false }))).toBe('')
    expect(panelMeta(props({ prs, hasMore: false, counts: undefined }))).toBe('188 shown')
  })

  it('says of how many in all the open ones are while the closed ones are read', () => {
    const open = { view: 'all' as const, prs: [pr(3), pr(2)], hasMore: false }
    expect(panelMeta(props({ ...open, isComing: true }))).toBe('2 of 188')
    expect(panelMeta(props({ ...open, prs: [], isComing: true }))).toBe('')
  })
})

describe('PrsBody', () => {
  it('offers the next older page while more remain', () => {
    expect(render(<PrsBody {...props({})} />)).toContain('Load older pull requests')
  })

  it('keeps the button that was pressed while the older ones load, so that the keyboard stays there', () => {
    const html = render(<PrsBody {...props({ loadingMore: true })} />)
    expect(html).toMatch(/<button[^>]*aria-disabled="true"[^>]*>.*Loading older pull requests/)
    expect(html).not.toContain('disabled=""')
  })

  it('shows no button once the last page is loaded', () => {
    expect(render(<PrsBody {...props({ hasMore: false })} />)).not.toContain('Load older pull requests')
  })

  it('offers the older ones too when no loaded one fits the search', () => {
    const html = render(<PrsBody {...props({ filter: { search: 'nothing', sort: LATEST_FIRST } })} />)
    expect(html).toContain('None of the 100 loaded pull requests fits this search.')
    expect(html).toContain('Load older pull requests')
  })

  it('says which ones could not be read above the ones that are here', () => {
    const failed = { state: 'closed' as const, error: { status: 502 } }
    const html = render(<PrsBody {...props({ view: 'all', prs: [pr(3)], hasMore: false, failed })} />)
    expect(html).toContain('The closed pull requests could not be loaded.')
    expect(html).toContain('change 3')
  })

  it('renders the appended older rows after the newest ones', () => {
    const prs = joinPages(
      Array.from({ length: 20 }, (_, i) => pr(28 - i)),
      Array.from({ length: 8 }, (_, i) => pr(8 - i)),
    )
    const html = render(<PrsBody {...props({ prs, hasMore: false })} />)
    expect(html).toContain('change 28')
    expect(html).toContain('change 1<')
  })
})
