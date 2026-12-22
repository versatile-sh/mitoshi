import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { ErrorState } from './ErrorState'

describe('ErrorState', () => {
  it('shows a rate limit with a resume time as a paused state with no retry', () => {
    const html = renderToStaticMarkup(
      <ErrorState
        error={{
          status: 429,
          data: { code: 'rate_limited', title: 'Too Many Requests', paused_until: '2026-12-19T22:30:00Z' },
        }}
        onRetry={() => {}}
      />,
    )
    expect(html).toContain('GitHub rate limit reached')
    expect(html).toMatch(/resumes at \d\d:\d\d/)
    expect(html).not.toContain('Try again')
    expect(html).not.toContain('role="alert"')
  })

  it('keeps the retry for an ordinary failure', () => {
    const html = renderToStaticMarkup(<ErrorState error={{ status: 502 }} onRetry={() => {}} />)
    expect(html).toContain('Try again')
  })

  it('says a message once when the detail repeats the title', () => {
    const html = renderToStaticMarkup(
      <ErrorState
        error={{ status: 404, data: { code: 'not_found', title: 'Not Found', detail: 'not found' } }}
      />,
    )
    expect(html.match(/not found/gi)).toHaveLength(1)
  })
})
