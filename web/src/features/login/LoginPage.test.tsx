import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import type { AppConfig } from '../../model/types'
import { LoginPage, Providers } from './LoginPage'
import type { AuthProvider, LoginSaid } from './read'

const github: AuthProvider = { id: 'github', kind: 'github', name: 'GitHub', url: '/auth/login/github' }
const okta: AuthProvider = { id: 'okta', kind: 'okta', name: 'Okta', url: '/auth/login/okta' }

const page = (config: AppConfig, said: LoginSaid = {}): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <LoginPage said={said} />
      </ConfigProvider>
    </Provider>,
  )

const looks = (html: string): string[] =>
  [...html.matchAll(/class="btn lg-provider (btn-[a-z]+)/g)].map(([, look]) => look ?? '')

beforeEach(() =>
  vi.stubGlobal('location', { pathname: '/login', search: '', origin: 'https://ci.acme.com', href: '' }),
)
afterEach(() => vi.unstubAllGlobals())

describe('LoginPage', () => {
  it('says that nobody signs in on a server of this machine, and leads on', () => {
    const html = page({ mode: 'local', repos: [] })
    expect(html).toContain('Nobody signs in here')
    expect(html).toContain('no account and no password')
    expect(html).toContain('Open Mitoshi')
    expect(html).not.toContain('Continue with')
  })

  it('greets a person who is signed in and offers no second sign-in', () => {
    const html = page({ mode: 'server', repos: [], user: 'ana' })
    expect(html).toContain('Signed in as ana')
    expect(html).toContain('Open Mitoshi')
    expect(html).not.toContain('Continue with')
  })

  it('asks a person who came with a company identity for the GitHub account', () => {
    const html = page({ mode: 'server', repos: [], user: 'sso' })
    expect(html).toContain('href="/auth/link"')
    expect(html).toContain('Link GitHub account')
  })

  it('says why an attempt did not work and gives its id to copy', () => {
    const html = page({ mode: 'server', repos: [] }, { error: 'no_access', request: 'a1B2' })
    expect(html).toContain('nobody gave this account access yet')
    expect(html).toContain('a1B2')
    expect(html).toContain('Copy the id of this attempt')
  })
})

describe('Providers', () => {
  it('makes the only way to sign in the main action', () => {
    const html = renderToStaticMarkup(<Providers providers={[github]} sample={false} />)
    expect(looks(html)).toEqual(['btn-primary'])
    expect(html).toContain('href="/auth/login/github"')
  })

  it('gives several ways the same weight', () => {
    const html = renderToStaticMarkup(<Providers providers={[github, okta]} sample={false} />)
    expect(looks(html)).toEqual(['btn-secondary', 'btn-secondary'])
  })

  it('leads into the sample data instead of an address that only a server has', () => {
    expect(renderToStaticMarkup(<Providers providers={[github]} sample />)).not.toContain('/auth/login')
  })
})
