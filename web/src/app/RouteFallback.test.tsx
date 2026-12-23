import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { PageTools } from '../ui/Page'
import { openingTitle, RouteFallback } from './RouteFallback'
import { parseRoute } from './route'

vi.stubGlobal('location', { pathname: '/', search: '' })

const titleOf = (at: string): string => openingTitle(parseRoute(at))

describe('openingTitle', () => {
  it('is the name the menu gives the page', () => {
    expect(titleOf('/')).toBe('Home')
    expect(titleOf('/alerting')).toBe('Alerting')
    expect(titleOf('/failures')).toBe('Failures')
    expect(titleOf('/cost')).toBe('Performance')
    expect(titleOf('/settings/github')).toBe('Settings')
  })

  it('is the repository on every tab of it', () => {
    expect(titleOf('/r/versatile-sh/vtc')).toBe('vtc')
    expect(titleOf('/r/versatile-sh/vtc/runs')).toBe('vtc')
  })

  it('is the number of a pull request until its title is read', () => {
    expect(titleOf('/pr/versatile-sh/vtc/7')).toBe('Pull request #7')
  })
})

describe('RouteFallback', () => {
  it('shows one name and the place of a panel', () => {
    const out = renderToStaticMarkup(<RouteFallback route={parseRoute('/alerting')} />)
    expect(out.match(/<h[1-6]/g)).toEqual(['<h1'])
    expect(out).toContain('>Alerting</h1>')
    expect(out).toContain('aria-busy="true"')
    expect(out).not.toContain('Fetching')
  })

  it('has the filters of the page in their place, where they wait for it', () => {
    const out = renderToStaticMarkup(
      <PageTools value={<button type="button">Repository</button>}>
        <RouteFallback route={parseRoute('/queue')} />
      </PageTools>,
    )
    expect(out).toContain('<div class="page-tools" inert=""><button type="button">Repository</button></div>')
  })
})
