import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../app/config'
import { NO_LIMIT, type Requests } from '../features/fleet/requestBudget'
import { RequestMeter } from './RequestMeter'

let answer: { data?: Requests | null; isLoading: boolean } = { isLoading: true }

vi.mock('../features/fleet/requestBudget', async (original) => ({
  ...(await original<typeof import('../features/fleet/requestBudget')>()),
  useRequestBudget: () => answer,
}))

const show = (given: typeof answer): string => {
  answer = given
  return renderToStaticMarkup(
    <ConfigProvider value={{ mode: 'local', repos: [] }}>
      <RequestMeter expanded />
    </ConfigProvider>,
  )
}
const wordsOf = (html: string) => html.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')

const budget = {
  limit: 5000,
  remaining: 4212,
  resetAt: '2026-12-22T21:42:00Z',
  share: { percent: 10, limit: 500, spent: 37 },
}

describe('the box "GitHub requests"', () => {
  it('shows what is left of a limit', () => {
    const html = show({ data: budget, isLoading: false })
    expect(wordsOf(html)).toMatch(/84% GitHub requests 4,212 left · renews/)
    expect(html).toContain('GitHub requests: 4,212 of 5,000 left')
  })

  it('says that there is no limit, without a number and without a part of a ring', () => {
    const html = show({ data: NO_LIMIT, isLoading: false })
    expect(wordsOf(html)).toMatch(/GitHub requests No limit/)
    expect(wordsOf(html)).not.toMatch(/\d|%/)
    expect(html).not.toContain('stroke-dasharray')
  })

  it('keeps its place while the first answer is on its way, and is not there when nothing is known', () => {
    expect(show({ isLoading: true })).toContain('req is-waiting')
    expect(show({ data: null, isLoading: false })).toBe('')
  })
})
