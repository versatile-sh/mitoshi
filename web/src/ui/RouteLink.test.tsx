import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../app/address.fixture'
import { RouteLink } from './RouteLink'

afterEach(() => {
  vi.unstubAllGlobals()
})

const reached = (by: 'onPointerDownCapture' | 'onKeyDownCapture' | 'onContextMenuCapture'): string => {
  let shown = ''
  const currentTarget = { setAttribute: (_name: string, to: string) => (shown = to) }
  RouteLink({ to: '/run/o/r/5/1?tab=jobs' }).props[by]({ currentTarget })
  return shown
}

describe('RouteLink', () => {
  it('is drawn with the place alone, so that it stays as it is when the time range changes', () => {
    expect(renderToStaticMarkup(<RouteLink to="/runs">Runs</RouteLink>)).toBe(
      '<a href="/runs" class="route-link">Runs</a>',
    )
  })

  it('keeps its own words for its menu when it says a filter itself', () => {
    const to = '/queue?label=linux&var-repo=acme/web'
    expect(RouteLink({ to }).props).toMatchObject({ href: to, 'data-context': to })
    expect(RouteLink({ to: '/queue?label=linux' }).props['data-context']).toBeUndefined()
  })

  it('takes the time range and the filters along as soon as someone reaches for it', () => {
    openBrowser('/runs?status=failed&range=7d&demo')
    for (const by of ['onPointerDownCapture', 'onKeyDownCapture', 'onContextMenuCapture'] as const)
      expect(reached(by), by).toBe('/run/o/r/5/1?tab=jobs&range=7d&demo')
  })
})
