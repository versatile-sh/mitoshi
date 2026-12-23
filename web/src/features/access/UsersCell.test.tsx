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

vi.stubGlobal('location', { pathname: '/', search: '' })

const user: UserRow = {
  login: 'ana',
  sub: 's1',
  email: 'ana@example.com',
  provider: 'github',
  roles: ['admin'],
  grants: [{ source: 'org:acme', role: 'admin', repos: [], withoutGitHub: false }],
  since: '2026-12-01T10:00:00Z',
  withoutGitHub: false,
}

const html = (config: AppConfig, users: UserRow[] = [user]): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <UsersCell users={users} />
      </ConfigProvider>
    </Provider>,
  )

describe('UsersCell person', () => {
  it('says who reads without a GitHub account', () => {
    expect(html({ mode: 'server', repos: [] })).not.toContain('No GitHub account')
    const out = html({ mode: 'server', repos: [] }, [
      { ...user, login: '', sub: '00u1', withoutGitHub: true },
    ])
    expect(out).toContain('00u1')
    expect(out).toContain('No GitHub account')
  })
})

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
