import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { SecretNotice } from './SecretNotice'
import { TokenTable } from './TokenTable'
import type { ApiToken } from './types'

const now = Date.parse('2026-12-19T00:00:00Z')

const token = (over: Partial<ApiToken>): ApiToken => ({
  id: 't',
  name: 'deploy',
  ownerKind: 'user',
  owner: 'alice',
  scopes: ['read', 'ingest'],
  repos: [],
  hint: 'wxyz',
  status: 'active',
  createdBy: 'alice',
  createdAt: '2026-12-01T00:00:00Z',
  expiresAt: '2027-03-01T00:00:00Z',
  lastUsedAt: '2026-12-18T23:00:00Z',
  revokedAt: null,
  ...over,
})

const render = (tokens: ApiToken[], showOwner = false): string =>
  renderToStaticMarkup(
    <TokenTable tokens={tokens} now={now} busy={false} showOwner={showOwner} onRevoke={() => {}} />,
  )

describe('TokenTable', () => {
  it('shows scopes, the last four characters, last use and the life left, never a secret', () => {
    const html = render([token({})])
    expect(html).toContain('deploy')
    expect(html).toContain('wxyz')
    expect(html).toContain('Read')
    expect(html).toContain('Ingest')
    expect(html).toContain('1 h ago')
    expect(html).toContain('d left')
    expect(html).not.toContain('mts_')
  })

  it('says All for a token with no repository limit and lists the limits otherwise', () => {
    expect(render([token({})])).toContain('>All<')
    expect(render([token({ repos: ['acme/*'] })])).toContain('acme/*')
  })

  it('shows Never for a token that was not used and offers revoke only while it is active', () => {
    const html = render([token({ lastUsedAt: null }), token({ id: 'r', status: 'revoked', name: 'old' })])
    expect(html).toContain('Never')
    expect(html).toContain('Revoked')
    expect(html.match(/aria-label="Revoke /g)).toHaveLength(1)
    expect(html).toContain('aria-label="Revoke deploy"')
  })

  it('names the owner in the admin view, a service account with its prefix', () => {
    const html = render([token({}), token({ id: 's', ownerKind: 'service', owner: 'ci-bot' })], true)
    expect(html).toContain('>Owner<')
    expect(html).toContain('alice')
    expect(html).toContain('sa:ci-bot')
    expect(render([token({})])).not.toContain('>Owner<')
  })
})

describe('SecretNotice', () => {
  it('shows the secret once with a copy button and a way to dismiss it', () => {
    const html = renderToStaticMarkup(<SecretNotice name="deploy" secret="mts_example" onDone={() => {}} />)
    expect(html).toContain('mts_example')
    expect(html).toContain('shown once')
    expect(html).toContain('aria-label="Copy token"')
    expect(html).toContain('Done')
  })
})
