import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { api } from '../api/api'
import { ConfigProvider } from '../app/config'
import { lastLook } from '../app/refresh'
import { ShownPlaceProvider } from '../app/route'
import { createStore } from '../app/store'
import type { FirstRead } from '../features/fleet/firstRead'
import type { AppConfig } from '../model/types'
import { RefreshControl } from './RefreshControl'

vi.mock('../app/urlState', async (original) => ({
  ...(await original<typeof import('../app/urlState')>()),
  useSearch: () => '',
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

const renderAt = (place: string, readMinutesAgo: Record<string, number>): string => {
  const store = createStore()
  const value = Object.entries(readMinutesAgo).map(([repo, minutes]) => ({
    repo,
    synced_at: new Date(Date.now() - minutes * 60_000).toISOString(),
    syncing: false,
    stored: 1,
  }))
  store.dispatch(api.util.upsertQueryEntries([{ endpointName: 'sync', arg: { org: '' }, value }]))
  return renderToStaticMarkup(
    <Provider store={store}>
      <ConfigProvider value={{ mode: 'local', repos: [], sync: 'on-demand' }}>
        <ShownPlaceProvider value={place}>
          <RefreshControl read={null} />
        </ShownPlaceProvider>
      </ConfigProvider>
    </Provider>,
  )
}

describe('RefreshControl', () => {
  it('on an on-demand server shows the data age and the GitHub refresh, with no interval beside it', () => {
    const out = render({ mode: 'local', repos: [], sync: 'on-demand' })
    expect(out).toContain('Not synced yet')
    expect(out).toContain('aria-label="Refresh from GitHub"')
    expect(out).toContain('aria-label="Refresh interval')
    expect(out).not.toContain('topbar-btn-text')
  })

  it('shows the age of the repository that the page is about, and of the oldest one where it is about all', () => {
    const minutes = { 'o/r': 5, 'o/old': 42 }
    expect(renderAt('/', minutes)).toContain('Synced 42m ago')
    expect(renderAt('/r/o/r/runs', minutes)).toContain('Synced 5m ago')
    expect(renderAt('/run/o/r/7/1', minutes)).toContain('Synced 5m ago')
    expect(renderAt('/pr/o/r/7', minutes)).toContain('Synced 5m ago')
  })

  it('shows on the page of an open run or pull request when that one was looked at', () => {
    lastLook.set({ repo: 'o/r', at: Date.now() })
    expect(renderAt('/pr/o/r/7', { 'o/r': 5 })).toContain('Synced now')
    expect(renderAt('/pr/o/other/7', { 'o/other': 5 })).toContain('Synced 5m ago')
    lastLook.set(null)
  })

  it('on a team server shows no data age and keeps auto refresh every minute', () => {
    const out = render({ mode: 'server', repos: [] })
    expect(out).not.toContain('Synced')
    expect(out).toContain('aria-label="Refresh now"')
    expect(out).toContain('<span class="topbar-btn-text">1m</span>')
  })
})
