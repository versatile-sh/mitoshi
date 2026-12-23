import { describe, expect, it, vi } from 'vite-plus/test'
import { drawn } from '../../testing/samples'
import { Rows } from './FleetPrsPage'
import { LATEST_FIRST, noPrFilter } from './list'
import type { PrSummary } from './types'

vi.stubGlobal('location', { pathname: '/prs', search: '' })

const pr = (number: number, over: Partial<PrSummary> = {}): PrSummary => ({
  repo: 'o/a',
  number,
  title: `Change ${number}`,
  author: 'ana',
  branch: `feat/${number}`,
  base: 'main',
  state: 'open',
  draft: false,
  url: '',
  updated_at: '2026-12-18T10:00:00Z',
  head_sha: '',
  checks: {
    total: 3,
    success: 2,
    failure: 1,
    running: 0,
    queued: 0,
    skipped: 0,
    cancelled: 0,
    state: 'failure',
    required_failing: ['build', 'lint'],
  },
  ...over,
})

type Props = Parameters<typeof Rows>[0]

const render = (prs: PrSummary[], over: Partial<Props> = {}, open: Partial<Props['open']> = {}): string =>
  drawn(
    <Rows
      open={{ prs, truncated: [], unreachable: [], ...open }}
      listed={prs}
      filter={{ ...noPrFilter, sort: LATEST_FIRST }}
      onRetry={() => {}}
      onFilter={() => {}}
      {...over}
    />,
    '/prs',
  )

describe('the pull requests of all repositories', () => {
  it('does not repeat on every row that the pull request is open, and says which one is a draft', () => {
    const html = render([pr(1), pr(2, { draft: true })])
    expect(html).not.toMatch(/>open</i)
    expect(html.match(/>Draft</g)).toHaveLength(1)
  })

  it('names the required checks that failed', () => {
    expect(render([pr(1)])).toContain('2 required checks failed: build, lint')
  })

  it('draws the first rows of a long list at once and keeps the room of the others', () => {
    const html = render(Array.from({ length: 50 }, (_, i) => pr(i + 1)))
    expect(html.match(/<tr/g)).toHaveLength(31)
    expect(html).toContain('padding-block-end:calc(20 * var(--row))')
  })

  it('says once what is missing, above the list', () => {
    const html = render([pr(1), pr(2)], {}, { truncated: ['o/a'], unreachable: ['o/b'] })
    expect(html.match(/Only the 100 most recent pull requests of a are listed\./g)).toHaveLength(1)
    expect(html).toContain('The pull requests of b could not be loaded.')
  })

  it('names two repositories of a thousand and counts the others', () => {
    const many = Array.from({ length: 1000 }, (_, i) => `o/r${i}`)
    const html = render([pr(1)], {}, { truncated: many, unreachable: many })
    expect(html).toContain('pull requests of r0, r1 and 998 more are listed.')
    expect(html).toContain('The pull requests of r0, r1 and 998 more could not be loaded.')
  })

  it('offers to clear the filters that find nothing', () => {
    expect(render([pr(1)], { listed: [] })).toContain('Clear the filters')
  })
})
