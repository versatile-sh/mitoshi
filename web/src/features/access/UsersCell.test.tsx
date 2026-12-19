import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import type { AppConfig } from '../../model/types'
import type { UserRow } from './types'
import { UsersCell } from './UsersCell'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.mock('../../lib/externalStore', async (original) => ({
  ...(await original<typeof import('../../lib/externalStore')>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}))

vi.stubGlobal('location', { hash: '', search: '' })

const user: UserRow = {
  login: 'ana',
  sub: 's1',
  email: 'ana@example.com',
  provider: 'github',
  roles: ['admin'],
  grants: [{ source: 'org:acme', role: 'admin', repos: [] }],
  since: '2026-12-01T10:00:00Z',
}

const html = (config: AppConfig): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <UsersCell users={[user]} />
      </ConfigProvider>
    </Provider>,
  )

describe('UsersCell end-session button', () => {
  it('is enabled on a team server', () => {
    const out = html({ mode: 'server', repos: [] })
    expect(out).toMatch(/<button[^>]*aria-label="End sessions of ana"/)
    expect(out).not.toMatch(/<button[^>]*disabled=""[^>]*aria-label="End sessions of ana"/)
  })

  it('is disabled in the demo, with the reason in a tooltip', () => {
    const out = html({ mode: 'demo', repos: [] })
    expect(out).toMatch(/<button[^>]*disabled=""[^>]*aria-label="End sessions of ana"/)
    expect(out).toContain('The demo is read only')
  })
})
