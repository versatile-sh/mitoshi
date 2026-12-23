import { describe, expect, it } from 'vite-plus/test'
import type { AppConfig } from '../../model/types'
import { loginProblem, loginRequired, readProviders, readSignOut } from './read'

describe('readProviders', () => {
  it('keeps well formed providers and names them', () => {
    expect(
      readProviders([
        { id: 'github', kind: 'github', display_name: 'GitHub', login_url: '/auth/login/github' },
        { id: 'okta', kind: 'okta', login_url: '/auth/login/okta' },
      ]),
    ).toEqual([
      { id: 'github', kind: 'github', name: 'GitHub', url: '/auth/login/github' },
      { id: 'okta', kind: 'okta', name: 'okta', url: '/auth/login/okta' },
    ])
  })
  it.each([
    ['not a list', { id: 'a' }],
    ['a login url that leaves the login path', [{ id: 'a', login_url: 'https://evil.example/x' }]],
    ['a protocol relative url', [{ id: 'a', login_url: '/auth/login//evil.example' }]],
    ['no id', [{ login_url: '/auth/login/x' }]],
    ['a non object entry', ['x', 3, null]],
  ])('drops %s', (_name, body) => {
    expect(readProviders(body)).toEqual([])
  })
})

describe('loginProblem', () => {
  const okta = { id: 'okta', kind: 'okta', name: 'Okta', url: '/auth/login/okta' }

  it('says nothing without an error', () => {
    expect(loginProblem({}, [okta])).toBeNull()
    expect(loginProblem({ reason: 'level_too_low' }, [okta])).toBeNull()
  })
  it('names the provider and what to do', () => {
    const said = { error: 'login_failed', reason: 'level_too_low', provider: 'okta', request: 'a1B2_c-3' }
    expect(loginProblem(said, [okta])).toEqual({
      text: 'This server asks for a stronger sign-in, such as a second factor at Okta.',
      request: 'a1B2_c-3',
    })
    expect(loginProblem({ ...said, provider: 'gone' }, [okta])?.text).toContain('at the provider.')
  })
  it('keeps the text of an error that needs no reason', () => {
    expect(loginProblem({ error: 'no_access', reason: 'unknown' }, [])?.text).toContain(
      'gave this account access',
    )
  })
  it.each([
    ['an unknown error', { error: '<script>' }, 'Sign-in failed. Try again.'],
    ['an unknown reason', { error: 'login_failed', reason: '<b>' }, 'Sign-in did not finish.'],
    ['a name of the prototype', { error: 'constructor', reason: 'toString' }, 'Sign-in failed. Try again.'],
  ])('answers %s with a line of its own', (_name, said, text) => {
    expect(loginProblem(said, [])?.text).toContain(text)
  })
  it('drops a request id that is not one', () => {
    expect(loginProblem({ error: 'login_failed', request: '<img src=x>' }, [])?.request).toBeNull()
  })
})

describe('readSignOut', () => {
  it('goes on only to the address of the server that leads to the provider', () => {
    expect(readSignOut({ status: 'ok', redirect: '/auth/logout/continue?ticket=abc' })).toBe(
      '/auth/logout/continue?ticket=abc',
    )
  })
  it.each([
    ['no redirect', { status: 'ok' }],
    ['another site', { redirect: 'https://evil.example/auth/logout/continue?ticket=a' }],
    ['a protocol relative address', { redirect: '//evil.example/auth/logout/continue?x' }],
    ['another path', { redirect: '/api/admin/audit' }],
    ['no object', 'ok'],
  ])('stays here for %s', (_name, body) => {
    expect(readSignOut(body)).toBeNull()
  })
})

describe('loginRequired', () => {
  const base: AppConfig = {
    mode: 'server',
    repos: [],
    providers: [{ id: 'github', kind: 'github', display_name: 'GitHub', login_url: '/auth/login/github' }],
  }
  it.each([
    ['anonymous team session', base, true],
    ['an SSO session that is not linked', { ...base, user: 'sso' }, true],
    ['a signed in user', { ...base, user: 'alice' }, false],
    ['local mode', { ...base, mode: 'local' as const }, false],
    ['a team server without providers', { ...base, providers: [] }, false],
  ])('%s', (_name, config, want) => {
    expect(loginRequired(config)).toBe(want)
  })
})
