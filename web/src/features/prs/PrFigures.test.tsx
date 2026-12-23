import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { PrFigures } from './PrFigures'
import { prSummary } from './testData'
import type { PrSummary } from './types'

vi.stubGlobal('location', { pathname: '/prs', search: '' })

const words = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ').replaceAll(/\s+/g, ' ')

const checks = { ...prSummary().checks, total: 3, success: 3, state: 'success' as const }

const waits = (number: number, created_at: string): PrSummary =>
  prSummary({ number, repo: 'o/shop', checks, review_decision: 'REVIEW_REQUIRED', created_at })

const draw = (prs: PrSummary[] | undefined): string => renderToStaticMarkup(<PrFigures prs={prs} />)

describe('the figures of the open pull requests', () => {
  it('count what waits for whom, name the oldest one and lead to them', () => {
    const html = draw([waits(8, '2026-12-10T00:00:00Z'), waits(5, '2026-12-01T00:00:00Z')])
    expect(html).toContain('href="/prs?needs=review"')
    expect(words(html)).toMatch(/Needs review .*2 .*Oldest: shop #5/)
    expect(html.match(/href="\/prs\?needs=/g)).toHaveLength(1)
  })

  it('keep their four places while the list loads and when nothing waits', () => {
    expect(draw(undefined).match(/<section/g)).toHaveLength(4)
    expect(words(draw([]))).toMatch(/0 .*Nothing needs a fix .*0 .*No check is running/)
  })

  it('do not call zero what nobody knows', () => {
    const { review_decision: _none, ...unread } = waits(1, '2026-12-01T00:00:00Z')
    expect(words(draw([unread])).match(/GitHub did not send the reviews/g)).toHaveLength(2)
  })
})
