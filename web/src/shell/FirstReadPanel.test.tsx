import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../app/config'
import { createStore } from '../app/store'
import type { Refusal } from '../features/fleet/firstRead'
import { setupApi } from '../features/onboarding/api'
import type { AppConfig } from '../model/types'
import { FirstReadPanel, RefusalNotice } from './FirstReadPanel'

const TOKENS = 'https://github.com/settings/personal-access-tokens'

const github = {
  source: 'gh',
  connected: true,
  scopes: null,
  rate: null,
  problem: '',
  tokenPage: `${TOKENS}/new?name=Mitoshi&actions=read`,
}

beforeAll(() => {
  vi.stubGlobal('location', { pathname: '/', search: '' })
})

afterAll(() => {
  vi.unstubAllGlobals()
})

const shown = async (refusals: Refusal[], mode: AppConfig['mode'] = 'local'): Promise<string> => {
  const store = createStore()
  await store.dispatch(setupApi.util.upsertQueryData('githubStatus', undefined, github))
  return renderToStaticMarkup(
    <Provider store={store}>
      <ConfigProvider value={{ mode, repos: refusals.map((r) => r.repo) }}>
        <FirstReadPanel read={{ state: 'refused', done: 1, total: 1, blank: true, refusals }} />
        <RefusalNotice refusals={refusals} />
      </ConfigProvider>
    </Provider>,
  )
}

const linksOf = (html: string): string[] =>
  [...html.matchAll(/<a [^>]*href="([^"]+)"/g)].map((m) => m[1] ?? '')

describe('a refusal of GitHub', () => {
  it('leads out of the page with the panel and with the notice above a page', async () => {
    const html = await shown([{ repo: 'acme/web', problem: 'no_permission' }])
    expect(linksOf(html)).toEqual([TOKENS, TOKENS])
    expect(html).toContain('Try again')
    const allow = 'https://github.com/orgs/acme/sso'
    const signOn = await shown([{ repo: 'acme/web', problem: 'sso_required', allow }])
    expect(linksOf(signOn)).toEqual([allow, allow])
  })

  it('does not send a person to a token that belongs to the server of a team', async () => {
    const team = await shown([{ repo: 'acme/web', problem: 'no_permission' }], 'server')
    expect(linksOf(team)).toEqual(['/settings/general', '/settings/general'])
  })

  it('opens the guide where GitHub named no page', async () => {
    const html = await shown([{ repo: 'acme/web', problem: 'sso_required' }])
    expect(linksOf(html)).toEqual([expect.stringMatching(/troubleshooting\.md#the-single-sign-on/)])
    expect(html.match(/How to allow the token/g)).toHaveLength(2)
  })
})
