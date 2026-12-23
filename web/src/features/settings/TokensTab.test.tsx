import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { readSettings } from './model'
import { TokensTab } from './TokensTab'

beforeAll(() => vi.stubGlobal('location', { pathname: '/settings/tokens', search: '' }))
afterAll(() => vi.unstubAllGlobals())

const textOf = (github: Record<string, unknown>): string => {
  const doc = readSettings({
    mode: 'local',
    writable: true,
    general: {},
    detectors: [],
    tokens: { github: { source: 'gh', configured: true, scopes: [], ...github }, ingest: {} },
  })
  if (!doc) throw new Error('the settings are not readable')
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'local', repos: [] }}>
        <TokensTab doc={doc} />
      </ConfigProvider>
    </Provider>,
  ).replace(/<[^>]+>/g, ' ')
}

const wordsOf = (rate: Record<string, unknown>): string =>
  textOf({ scopes_known: true, ...rate }).replace(/\s+/g, ' ')

describe('the rights of the token', () => {
  it('names the scopes that GitHub reports', () => {
    expect(textOf({ scopes: ['repo', 'workflow'], scopes_known: true })).toMatch(/repo\s+workflow/)
  })

  it('says that a token without a scope reads public data only', () => {
    expect(textOf({ scopes_known: true })).toContain('Public data only')
  })

  describe('when GitHub does not tell them', () => {
    it('says so, and which reads worked and which were refused', () => {
      const text = textOf({
        scopes_known: false,
        reads: [
          { right: 'actions', worked: true },
          { right: 'checks', worked: false },
          { right: 'pull_requests', worked: true },
        ],
      })
      expect(text).not.toContain('Public data only')
      expect(text).toContain('GitHub does not tell the rights of this kind of token')
      expect(text).toContain('Actions, Pull requests')
      expect(text).toContain('GitHub refused: Checks.')
    })

    it('claims nothing before the first read', () => {
      const text = textOf({ scopes_known: false })
      expect(text).toContain('Nothing was read with it yet')
      expect(text).not.toContain('refused')
    })
  })
})

describe('the requests that GitHub still accepts', () => {
  it('are counted against the limit of the hour', () => {
    const said = wordsOf({ rate_remaining: 4000, rate_limit: 5000 })
    expect(said).toContain('4,000 of 5,000')
    expect(said).toContain('GitHub counts them by the hour.')
  })

  it('have no limit on a GitHub that does not count them', () => {
    const said = wordsOf({ rate_remaining: null, rate_limit: null, no_limit: true })
    expect(said).toContain('No limit')
    expect(said).toContain('This GitHub does not count them.')
    expect(said).not.toMatch(/Not known yet|\b0\b|%/)
  })

  it('are not known while GitHub said nothing', () => {
    expect(wordsOf({ rate_remaining: null, rate_limit: null })).toContain('Not known yet')
  })
})
