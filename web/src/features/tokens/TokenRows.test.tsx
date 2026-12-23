import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { SecretNotice } from './SecretNotice'
import { TokenRows } from './TokenRows'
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
    <TokenRows
      label="Tokens"
      tokens={tokens}
      now={now}
      showOwner={showOwner}
      onRevoke={() => Promise.resolve('')}
    />,
  )

describe('TokenRows', () => {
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

  it('says which repositories a token reaches', () => {
    expect(render([token({})])).toContain('every repository')
    expect(render([token({ repos: ['acme/*'] })])).toContain('only acme/*')
  })

  it('says that a token was never used and offers to revoke only an active one', () => {
    const html = render([token({ lastUsedAt: null }), token({ id: 'r', status: 'revoked', name: 'old' })])
    expect(html).toContain('Never used')
    expect(html).toContain('Revoked')
    expect(html.match(/aria-label="Revoke /g)).toHaveLength(1)
    expect(html).toContain('aria-label="Revoke deploy"')
  })

  it('names the owner only where the tokens of everyone stand', () => {
    const mine = token({ owner: 'gh|1002/bruno-costa' })
    const machine = token({ id: 's', ownerKind: 'service', owner: 'ci-bot' })
    const html = render([mine, machine], true)
    expect(html).toContain('bruno-costa')
    expect(html).not.toContain('gh|1002')
    expect(html).toContain('Service account ci-bot')
    expect(render([mine])).not.toContain('bruno-costa')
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
