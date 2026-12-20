import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { PrsBody, PrsControls, panelMeta } from './PrsTab'
import { joinPages } from './derive'
import type { PrSummary } from './types'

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
  search: '',
  onSearch: () => {},
  loading: false,
  stale: false,
  error: null,
  onRetry: () => {},
  ...over,
})

describe('PrsControls', () => {
  it('shows the real totals in the segments', () => {
    const html = renderToStaticMarkup(<PrsControls {...props({})} />)
    expect(html).toContain('Open 0')
    expect(html).toContain('Closed 188')
    expect(html).toContain('All 188')
  })

  it('names the loaded rows a search covers', () => {
    expect(renderToStaticMarkup(<PrsControls {...props({})} />)).toContain('Search 100 loaded')
  })

  it('keeps the segments plain while the totals are unknown', () => {
    const html = renderToStaticMarkup(<PrsControls {...props({ counts: undefined })} />)
    expect(html).toContain('>Closed<')
    expect(html).not.toContain('Closed 188')
  })
})

describe('panelMeta', () => {
  it('says how many of the total are loaded', () => {
    expect(panelMeta(props({}))).toBe('100 most recent of 188')
  })

  it('counts a search against the loaded rows only', () => {
    expect(panelMeta(props({ search: 'change 188' }))).toBe('1 of 100 loaded')
  })

  it('says shown once every row is loaded', () => {
    const prs = Array.from({ length: 188 }, (_, i) => pr(188 - i))
    expect(panelMeta(props({ prs, hasMore: false }))).toBe('188 shown')
  })
})

describe('PrsBody', () => {
  it('offers the next older page while more remain', () => {
    expect(renderToStaticMarkup(<PrsBody {...props({})} />)).toContain('Load older pull requests')
  })

  it('shows no button once the last page is loaded', () => {
    expect(renderToStaticMarkup(<PrsBody {...props({ hasMore: false })} />)).not.toContain(
      'Load older pull requests',
    )
  })

  it('renders the appended older rows after the newest ones', () => {
    const prs = joinPages(
      Array.from({ length: 100 }, (_, i) => pr(188 - i)),
      Array.from({ length: 88 }, (_, i) => pr(88 - i)),
    )
    const html = renderToStaticMarkup(<PrsBody {...props({ prs, hasMore: false })} />)
    expect(html).toContain('change 188')
    expect(html).toContain('change 1<')
  })
})
