import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { NoRun } from './NoRun'

const shown = (status: number, data: object): string =>
  renderToStaticMarkup(
    <NoRun repo="o/r" error={{ status, data: { status, ...data } }} onRetry={() => undefined} />,
  )

describe('a run that is not here', () => {
  it('names the reasons and the way on when there is none for this reader', () => {
    const html = shown(404, { code: 'not_found', title: 'Not Found' })
    expect(html).toContain('This run could not be found')
    expect(html).toContain('the link is wrong')
    expect(html).toContain('Open the repository runs')
  })

  it('never blames the link when GitHub was only slow', () => {
    const html = shown(504, {
      code: 'timed_out',
      title: 'This took too long',
      detail: 'the answer was not ready within 28 seconds',
      retry_after_s: 5,
    })
    expect(html).toContain('This took too long')
    expect(html).toContain('What was read so far is kept')
    expect(html).toContain('Try again')
    expect(html).not.toContain('deleted')
    expect(html).not.toContain('link is wrong')
  })

  it('says what went wrong for any other failure', () => {
    for (const [status, title] of [
      [429, 'GitHub refuses more requests'],
      [502, 'GitHub could not be reached'],
      [500, 'Internal Server Error'],
    ] as const) {
      const html = shown(status, { code: 'x', title })
      expect(html).toContain(title)
      expect(html).not.toContain('deleted')
    }
  })
})
