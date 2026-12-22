import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../app/config'
import { createStore } from '../app/store'
import type { FirstRead } from '../features/fleet/firstRead'
import type { AppConfig } from '../model/types'
import { RefreshControl } from './RefreshControl'

vi.mock('../app/urlState', async (original) => ({
  ...(await original<typeof import('../app/urlState')>()),
  useSearch: () => '',
}))

vi.mock('../app/route', async (original) => ({
  ...(await original<typeof import('../app/route')>()),
  useScopeRepo: () => null,
}))
vi.mock('../features/workspace/org', async (original) => ({
  ...(await original<typeof import('../features/workspace/org')>()),
  useActiveOrg: () => '',
}))

const render = (config: AppConfig, read: FirstRead | null = null): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <RefreshControl read={read} />
      </ConfigProvider>
    </Provider>,
  )

describe('RefreshControl', () => {
  it('on an on-demand server shows the data age and the GitHub refresh, with no interval beside it', () => {
    const out = render({ mode: 'local', repos: [], sync: 'on-demand' })
    expect(out).toContain('Not synced yet')
    expect(out).toContain('aria-label="Refresh from GitHub"')
    expect(out).toContain('aria-label="Refresh interval')
    expect(out).not.toContain('topbar-btn-text')
  })

  it('on a team server shows no data age and keeps auto refresh every minute', () => {
    const out = render({ mode: 'server', repos: [] })
    expect(out).not.toContain('Synced')
    expect(out).toContain('aria-label="Refresh now"')
    expect(out).toContain('<span class="topbar-btn-text">1m</span>')
  })
})
