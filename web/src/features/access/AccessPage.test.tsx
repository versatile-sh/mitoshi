import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import type { AppConfig } from '../../model/types'
import { AccessBody } from './AccessPage'
import type { Access, BindingRow, UserRow } from './types'

const line = (over: Partial<BindingRow> = {}): BindingRow => ({
  provider: 'okta',
  kind: 'group',
  value: 'testers',
  role: 'viewer',
  repos: [],
  withoutGitHub: false,
  ...over,
})

const person = (over: Partial<UserRow> = {}): UserRow => ({
  login: 'ana',
  sub: '00u1',
  email: 'ana@acme.com',
  provider: 'okta',
  roles: ['viewer'],
  grants: [],
  since: '',
  withoutGitHub: false,
  ...over,
})

const access = (over: Partial<Access> = {}): Access => ({
  providers: [{ id: 'okta', kind: 'oidc', name: 'Company SSO', url: 'https://ci.acme.com/auth/login/okta' }],
  bindings: [line()],
  users: [],
  roleNames: ['viewer', 'maintainer', 'admin', 'auditor'],
  editable: true,
  persistent: true,
  version: 1,
  appReads: true,
  ...over,
})

const saver = { save: () => {}, saving: false, saved: '', problem: '' }

const page = (doc: Partial<Access>, config: AppConfig = { mode: 'local', repos: [] }): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <AccessBody access={access(doc)} saver={saver} />
      </ConfigProvider>
    </Provider>,
  )

const NONE = 'This server uses none.'

const signOut = (html: string): string => /<button[^>]*aria-label="Sign ana out"[^>]*>/.exec(html)?.[0] ?? ''

beforeEach(() => vi.stubGlobal('location', { pathname: '/', search: '', href: 'https://ci.acme.com/' }))

describe('the lines that give a role', () => {
  it('can be changed and added to where the server keeps them', () => {
    const html = page({})
    expect(html).toContain('Group testers')
    expect(html).toContain('id="set-new-line"')
    expect(html).not.toContain(NONE)
  })

  it('are shown, and can only be read, where the server takes no change', () => {
    const html = page({ editable: false })
    expect(html).toContain('Group testers')
    expect(html).toContain('which cannot be changed on this page')
    expect(html).not.toContain('id="set-new-line"')
    expect(html).not.toContain(NONE)
  })

  it('are said to be missing only when there is not one', () => {
    const html = page({ editable: false, bindings: [] })
    expect(html).toContain(NONE)
    expect(html).not.toContain('id="set-new-line"')
  })
})

describe('the people who are signed in', () => {
  it('are named by their address when they have no GitHub login, and it says so', () => {
    const html = page({ users: [person({ login: '', email: 'carla@acme.com', withoutGitHub: true })] })
    expect(html).toContain('carla@acme.com')
    expect(html).toContain('Company SSO, no GitHub account')
    expect(html).toContain('aria-label="Sign carla@acme.com out"')
  })

  it('show how far a role reaches, with the names under the pointer', () => {
    const repos = ['acme/site', 'acme/api', 'acme/docs']
    const grant = { role: 'viewer', repos, source: 'binding 1: group=testers', withoutGitHub: false }
    const html = page({ users: [person({ grants: [grant] })] })
    expect(html).toContain('3 repositories')
    expect(html).toContain('aria-description="acme/site, acme/api, acme/docs"')
  })

  it('can be signed out on a server, and not in the demo, which says why', () => {
    expect(signOut(page({ users: [person()] }))).toMatch(/^<button(?!.*disabled)/)
    const demo = page({ users: [person()] }, { mode: 'demo', repos: [] })
    expect(signOut(demo)).toContain('disabled')
    expect(demo).toContain('aria-description="The demo is read only')
  })
})
