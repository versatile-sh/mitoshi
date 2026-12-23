import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { ErrorState } from './ErrorState'
import { OrgScope } from './OrgScope'

const unread = (retry_after_s?: number): string =>
  renderToStaticMarkup(
    <ErrorState
      error={{
        status: 0,
        data: {
          code: 'unread',
          title: '1 repository could not be read',
          detail: 'GitHub did not answer in time.',
          retry_after_s,
        },
      }}
      onRetry={() => {}}
    />,
  )

const about = (repo: string, error: unknown = { status: 502, data: { title: 'Bad Gateway' } }): string =>
  renderToStaticMarkup(
    <OrgScope.Provider value="acme">
      <ErrorState error={error} repo={repo} onRetry={() => {}} />
    </OrgScope.Provider>,
  )

describe('ErrorState', () => {
  it('names the repository it was asked for alone, as the filter names it', () => {
    expect(about('acme/web')).toContain('<p class="error-title">web could not be read</p>')
    expect(about('other/web')).toContain('<p class="error-title">other/web could not be read</p>')
    expect(about('')).toContain('<p class="error-title">Bad Gateway</p>')
  })

  it('keeps saying of a repository whose answer is late that it is late', () => {
    const late = { status: 504, data: { code: 'timed_out', title: 'This took too long', retry_after_s: 5 } }
    expect(about('acme/web', late)).toContain('<p class="error-title">This took too long</p>')
  })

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

  it('offers to load the page again, not the request, when a part of the page did not arrive', () => {
    const missing = new TypeError('Failed to fetch dynamically imported module: /assets/run.js')
    const html = renderToStaticMarkup(<ErrorState error={missing} onRetry={() => {}} />)
    expect(html).toContain('Reload the page to get it.')
    expect(html).toContain('Reload the page</')
    expect(html).not.toContain('Try again')
  })

  it('says of an answer that was late that the page comes back by itself, and still lets a person ask', () => {
    const html = renderToStaticMarkup(
      <ErrorState
        error={{
          status: 504,
          data: {
            code: 'timed_out',
            title: 'This took too long',
            detail: 'the answer was not ready within 28 seconds',
            retry_after_s: 5,
          },
        }}
        onRetry={() => {}}
      />,
    )
    expect(html).toContain('The answer was not ready within 28 seconds.')
    expect(html).toContain('this page asks again by itself')
    expect(html).toContain('Try again')
    expect(html).not.toContain('Retry in')
  })

  it('leaves the words of a change that took too long alone', () => {
    const html = renderToStaticMarkup(
      <ErrorState
        error={{
          status: 504,
          data: { code: 'timed_out', title: 'This took too long', detail: 'look first' },
        }}
      />,
    )
    expect(html).toContain('Look first.')
    expect(html).not.toContain('error-hint')
  })

  it('says what was not read and that the page asks again, without a code that helps nobody', () => {
    expect(unread(40)).toContain('1 repository could not be read')
    expect(unread(40)).toContain('GitHub did not answer in time.')
    expect(unread(40)).toContain('This page asks again by itself.')
    expect(unread()).not.toContain('asks again')
    expect(unread(40)).toContain('Try again')
    expect(unread(40)).not.toContain('unread')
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
