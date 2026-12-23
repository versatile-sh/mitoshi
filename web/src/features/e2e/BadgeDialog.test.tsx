import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { BadgeClosed, BadgeSnippet } from './BadgeDialog'
import type { OpenBadge } from './badgeText'
import { ResultsMenu } from './StatList'

const stay = (address: string): void => {
  const u = new URL(address)
  vi.stubGlobal('location', { pathname: u.pathname, search: '', origin: u.origin, hostname: u.hostname })
}

const shop: OpenBadge = { repo: 'acme/shop', branches: [], workflows: [] }

const snippet = (over: Partial<OpenBadge> = {}): string =>
  renderToStaticMarkup(<BadgeSnippet badge={{ ...shop, ...over }} />)

beforeEach(() => {
  setTransport(createTransport('server'))
  stay('https://ci.example.com/')
})

afterEach(() => vi.unstubAllGlobals())

describe('an open badge', () => {
  it('shows the picture of the server, its Markdown and who can see it', () => {
    const markup = snippet()
    expect(markup).toContain('src="/badge/acme/shop.svg"')
    expect(markup).toContain('[![Test results](https://ci.example.com/badge/acme/shop.svg)]')
    expect(markup).toContain('Anybody who has the address sees it, without a login.')
    expect(markup).toContain('they must reach ci.example.com.')
  })

  it('offers a choice only of what the configuration names', () => {
    expect(snippet()).not.toContain('<select')
    const markup = snippet({ branches: ['release'], workflows: ['e2e'] })
    expect([...markup.matchAll(/<option[^>]*>([^<]*)</g)].map((m) => m[1])).toEqual([
      'Default branch',
      'release',
      'Any workflow',
      'e2e',
    ])
  })

  it('says that nobody else can open an address of this machine', () => {
    stay('http://127.0.0.1:7788/')
    expect(snippet()).toContain('Only this machine reaches 127.0.0.1, so GitHub cannot show the picture.')
  })

  it('has a picture in the sample data, which has no server', () => {
    setTransport(createTransport('demo'))
    expect(snippet()).toContain('src="/demo/badge.svg"')
  })
})

describe('a badge that is not open', () => {
  it('gives the lines that open it and says what follows', () => {
    const markup = renderToStaticMarkup(<BadgeClosed repo="acme/api" />)
    expect(markup).toContain('- { repo: acme/api }')
    expect(markup).toContain('From then on anybody who has the address sees how its tests ended')
    expect(markup).not.toContain('<img')
  })
})

describe('the menu of the results', () => {
  const csv = { path: 'e2e', params: {}, name: 'the runs' }

  it('is there for the badge of a repository of GitHub and not for one of this machine', () => {
    expect(renderToStaticMarkup(<ResultsMenu repo="acme/shop" />)).toContain('More about these results')
    expect(renderToStaticMarkup(<ResultsMenu repo="local/app" />)).toBe('')
    expect(renderToStaticMarkup(<ResultsMenu repo="" />)).toBe('')
  })

  it('is there for the file of a list, and says when its rows are from an earlier answer', () => {
    expect(renderToStaticMarkup(<ResultsMenu repo="" csv={csv} />)).toContain('More about these results')
    expect(renderToStaticMarkup(<ResultsMenu repo="" csv={csv} />)).not.toContain('stale')
    expect(renderToStaticMarkup(<ResultsMenu repo="" csv={csv} stale />)).toContain('stale')
  })
})
