import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import type { AppConfig } from '../../model/types'
import { AccessBody } from './AccessPage'
import { countOf, LinkRows, linksNamed } from './Linked'
import type { Access, BindingRow, LinkRow, UserRow } from './types'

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
afterEach(() => vi.unstubAllGlobals())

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

const linked = (over: Partial<LinkRow> = {}): LinkRow => ({
  login: 'ana',
  provider: 'Company SSO',
  issuer: 'https://id.acme.com',
  sub: '00u1',
  since: '2026-12-01T10:00:00Z',
  ...over,
})

const linkRows = (rows: LinkRow[], config: AppConfig = { mode: 'server', repos: [] }): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <LinkRows rows={rows} users={[person({ login: 'Ana' })]} now={Date.parse('2026-12-23T10:00:00Z')} />
      </ConfigProvider>
    </Provider>,
  )

const words = (html: string): string => html.replaceAll(/<[^>]*>/g, '')

describe('the linked GitHub accounts', () => {
  it('have a place only where people sign in with another provider than GitHub', () => {
    expect(page({})).toContain('id="set-links"')
    const github = {
      id: 'github',
      kind: 'github',
      name: 'GitHub',
      url: 'https://ci.acme.com/auth/login/github',
    }
    expect(page({ providers: [github] })).not.toContain('id="set-links"')
  })

  it('say whose they are, with the address of a person who is signed in', () => {
    const html = linkRows([linked()])
    expect(words(html)).toContain('Belongs to 00u1 of Company SSO')
    expect(html).toContain('ana@acme.com')
  })

  it('say what a release takes from the person, in the row and in the name of its button', () => {
    const html = linkRows([linked()])
    expect(words(html)).toContain('Signs ana out and ends their API tokens')
    expect(html).toContain('aria-label="Release ana, sign them out and end their API tokens"')
  })

  it('name the address of an issuer that no provider has, and nothing for a link from before it was kept', () => {
    expect(words(linkRows([linked({ provider: '' })]))).toContain('Belongs to 00u1 of https://id.acme.com')
    expect(words(linkRows([linked({ provider: '', issuer: '' })]))).toMatch(/Belongs to 00u1(?! of)/)
  })

  it('are found by every word of the search', () => {
    const rows = [linked(), linked({ login: 'bruno', sub: '00u2' })]
    expect(linksNamed(rows, 'company 00U2').map((l) => l.login)).toEqual(['bruno'])
    expect(linksNamed(rows, ' ')).toHaveLength(2)
  })

  it.each([
    ['all of them', { rows: [linked()], more: false }, { rows: [linked()], more: false }, '', '1 account'],
    [
      'what fits',
      { rows: [linked(), linked()], more: false },
      { rows: [linked()], more: false },
      'a',
      '1 of 2 accounts',
    ],
    [
      'the newest',
      { rows: [linked()], more: true },
      { rows: [linked()], more: true },
      '',
      'The newest 1, search for the others',
    ],
    ['what the server found', { rows: [linked()], more: true }, { rows: [], more: false }, 'x', '0 that fit'],
    [
      'the newest it found',
      { rows: [linked()], more: true },
      { rows: [linked()], more: true },
      'x',
      'The newest 1 that fit',
    ],
  ])('are counted: %s', (_, all, shown, query, text) => {
    expect(countOf(all, shown, query)).toBe(text)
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
