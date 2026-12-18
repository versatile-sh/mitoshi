import { describe, expect, it } from 'vite-plus/test'
import type { AppConfig } from '../../model/types'
import { loginErrorText, loginRequired, readProviders } from './read'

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

describe('loginErrorText', () => {
  it('maps known codes and hides the unknown ones behind a generic line', () => {
    expect(loginErrorText(undefined)).toBeNull()
    expect(loginErrorText('no_access')).toContain('access binding')
    expect(loginErrorText('<script>')).toBe('Sign-in failed. Try again.')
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
