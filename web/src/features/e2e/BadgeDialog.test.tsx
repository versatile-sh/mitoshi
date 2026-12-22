import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { BadgeAction, BadgeClosed, BadgeSnippet } from './BadgeDialog'
import type { OpenBadge } from './badgeText'

const stay = (address: string): void => {
  const u = new URL(address)
  vi.stubGlobal('location', {
    origin: u.origin,
    pathname: u.pathname,
    hostname: u.hostname,
    hash: '',
    search: '',
  })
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
    expect(markup).toContain('src="badge/acme/shop.svg"')
    expect(markup).toContain('[![Browser tests](https://ci.example.com/badge/acme/shop.svg)]')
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
    expect(snippet()).toContain('src="demo/badge.svg"')
  })
})

describe('a badge that is not open', () => {
  it('gives the lines that open it and says what follows', () => {
    const markup = renderToStaticMarkup(<BadgeClosed repo="acme/api" />)
    expect(markup).toContain('- { repo: acme/api }')
    expect(markup).toContain('From then on anybody who has the address sees how its browser tests ended')
    expect(markup).not.toContain('<img')
  })
})

describe('the action on the page', () => {
  it('is there for a repository of GitHub and not for one of this machine', () => {
    expect(renderToStaticMarkup(<BadgeAction repo="acme/shop" />)).toContain('Badge')
    expect(renderToStaticMarkup(<BadgeAction repo="local/app" />)).toBe('')
  })
})
