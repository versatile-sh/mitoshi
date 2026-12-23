import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../../app/address.fixture'
import type { Mode } from '../../model/types'
import { loginTarget, redirectToLogin, returnToAsked } from './redirect'

describe('loginTarget', () => {
  it.each<[string, unknown, Mode, string, string | null]>([
    ['a 401 in team mode', 401, 'server', '/runs/o/r', '/login'],
    ['a 401 already on the login page', 401, 'server', '/login?error=no_access', null],
    ['a 401 in local mode', 401, 'local', '/', null],
    ['a 401 in the demo', 401, 'demo', '/', null],
    ['a 404 in team mode', 404, 'server', '/', null],
    ['a network failure', 'FETCH_ERROR', 'server', '/', null],
  ])('%s', (_name, status, mode, at, want) => {
    expect(loginTarget(status, mode, at)).toBe(want)
  })
})

describe('a link that is opened before the sign-in', () => {
  const ASKED = '/run/acme/web/12/1?tab=jobs&range=7d'

  beforeEach(() => {
    const kept = new Map<string, string>()
    vi.stubGlobal('sessionStorage', {
      getItem: (key: string) => kept.get(key) ?? null,
      setItem: (key: string, value: string) => void kept.set(key, value),
      removeItem: (key: string) => void kept.delete(key),
    })
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows its page after it', () => {
    const { assign } = openBrowser(ASKED)
    redirectToLogin(401, 'server')
    expect(assign.mock.calls).toEqual([['/login']])
    const back = openBrowser('/')
    returnToAsked()
    expect(back.bar()).toBe(ASKED)
  })

  it('waits for it while a sign-in fails, and is followed once', () => {
    openBrowser(ASKED)
    redirectToLogin(401, 'server')
    const failed = openBrowser('/login?error=no_access')
    returnToAsked()
    expect(failed.bar()).toBe('/login?error=no_access')
    openBrowser('/')
    returnToAsked()
    const later = openBrowser('/')
    returnToAsked()
    expect(later.bar()).toBe('/')
  })
})
