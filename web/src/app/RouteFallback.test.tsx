import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { openingTitle, RouteFallback } from './RouteFallback'
import { parseRoute } from './route'

vi.stubGlobal('location', { hash: '', search: '' })

const titleOf = (hash: string): string => openingTitle(parseRoute(hash))

describe('openingTitle', () => {
  it('is the name the menu gives the page', () => {
    expect(titleOf('#/')).toBe('Home')
    expect(titleOf('#/alerting')).toBe('Alerting')
    expect(titleOf('#/cost')).toBe('CI cost')
    expect(titleOf('#/settings/github')).toBe('Settings')
  })

  it('is the repository on every tab of it', () => {
    expect(titleOf('#/r/versatile-sh/vtc')).toBe('vtc')
    expect(titleOf('#/r/versatile-sh/vtc/runs')).toBe('vtc')
  })

  it('is the number of a pull request until its title is read', () => {
    expect(titleOf('#/pr/versatile-sh/vtc/7')).toBe('Pull request #7')
  })
})

describe('RouteFallback', () => {
  it('shows one name and the place of a panel', () => {
    const out = renderToStaticMarkup(<RouteFallback route={parseRoute('#/alerting')} />)
    expect(out.match(/<h[1-6]/g)).toEqual(['<h1'])
    expect(out).toContain('>Alerting</h1>')
    expect(out).toContain('aria-busy="true"')
    expect(out).not.toContain('Fetching')
  })
})
