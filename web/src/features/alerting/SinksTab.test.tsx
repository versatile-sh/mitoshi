import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { SinksTab } from './SinksTab'
import type { AlertSink } from './types'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { hash: '', search: '' })

const sink = (over: Partial<AlertSink>): AlertSink => ({
  id: 'browser-tests',
  kind: 'teams',
  target: 'prod-01.westeurope.logic.azure.com',
  on: ['broken_test', 'flaky_rate:20'],
  repos: [],
  url_env: 'MITOSHI_TEAMS_URL',
  summary: '',
  enabled: true,
  yaml: '',
  ...over,
})

const text = (over: Partial<AlertSink>): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <SinksTab
        view={{
          config_file: '',
          sampler: false,
          detectors: [],
          rules: [],
          external: [],
          sinks: [sink(over)],
        }}
      />
    </Provider>,
  ).replace(/<[^>]+>/g, '')

describe('SinksTab', () => {
  it('says what a sink sends, where and about which repositories', () => {
    const out = text({})
    expect(out).toContain('Microsoft Teams')
    expect(out).toContain('Sends when a browser test breaks or the flaky rate goes above 20%.')
    expect(out).toContain('Posts to prod-01.westeurope.logic.azure.com about every repository.')
    expect(text({ repos: ['acme/shop', 'beta/*'] })).toContain('about acme/shop and beta/*.')
    expect(text({ repos: ['acme/shop', 'beta/*'], repos_hidden: 2 })).toContain(
      'about acme/shop, beta/* and 2 more.',
    )
  })

  it('says that nothing is delivered while the variable is empty', () => {
    expect(text({ target: '' })).toContain('Variable MITOSHI_TEAMS_URL is not set, so nothing is delivered.')
  })
})
