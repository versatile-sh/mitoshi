import { describe, expect, it } from 'vite-plus/test'
import {
  accountProblem,
  emptyTokenForm,
  formProblem,
  lifeText,
  parseRepos,
  toggleScope,
  toTokenWire,
} from './model'
import type { ApiToken, TokenLimits } from './types'

const limits: TokenLimits = {
  defaultDays: 90,
  maxDays: 365,
  maxTokens: 50,
  scopes: ['read', 'ingest', 'metrics', 'admin'],
}

const token = (over: Partial<ApiToken>): ApiToken => ({
  id: 't',
  name: 'n',
  ownerKind: 'user',
  owner: 'alice',
  scopes: ['read'],
  repos: [],
  hint: 'abcd',
  status: 'active',
  createdBy: 'alice',
  createdAt: '2026-12-19T00:00:00Z',
  expiresAt: '2026-12-29T00:00:00Z',
  lastUsedAt: null,
  revokedAt: null,
  ...over,
})

describe('parseRepos', () => {
  it('splits on commas and spaces, lower-cases and drops repeats', () => {
    expect(parseRepos(' Acme/Web, acme/* acme/web ,, ')).toEqual(['acme/web', 'acme/*'])
    expect(parseRepos('')).toEqual([])
  })
})

describe('formProblem', () => {
  const ok = { ...emptyTokenForm(limits), name: 'deploy' }
  it.each([
    ['a ready form', ok, ''],
    ['no name', { ...ok, name: '  ' }, 'Name the token'],
    ['no scope', { ...ok, scopes: [] }, 'at least one thing'],
    ['no days', { ...ok, days: 0 }, 'Expiry is 1 to 365'],
    ['too many days', { ...ok, days: 366 }, 'Expiry is 1 to 365'],
    ['a bad repository', { ...ok, repos: 'acme' }, '"acme" is not owner/name'],
  ])('%s', (_name, form, want) => {
    expect(formProblem(form, limits)).toContain(want)
    if (want === '') expect(formProblem(form, limits)).toBe('')
  })
})

describe('toTokenWire', () => {
  it('trims the name and normalises the limits', () => {
    expect(toTokenWire({ name: ' ci ', scopes: ['ingest'], repos: 'ACME/*', days: 30 })).toEqual({
      name: 'ci',
      scopes: ['ingest'],
      repos: ['acme/*'],
      expires_in_days: 30,
    })
  })
})

describe('toggleScope', () => {
  it('adds and removes a scope in a fixed order', () => {
    expect(toggleScope(['admin'], 'read', true)).toEqual(['read', 'admin'])
    expect(toggleScope(['read', 'admin'], 'read', false)).toEqual(['admin'])
  })
})

describe('accountProblem', () => {
  it.each([
    ['ci-bot', '', true],
    ['CI_Bot', '', true],
    ['', '', false],
    ['bad name', '', false],
    ['ci', 'web', false],
  ])('%s with %s', (name, repos, ok) => {
    const got = accountProblem({ name, repos, role: 'viewer', description: '' })
    expect(got === '').toBe(ok)
  })
})

describe('lifeText', () => {
  const now = Date.parse('2026-12-19T00:00:00Z')
  it.each([
    [token({}), '10 d left'],
    [token({ expiresAt: '2026-12-19T05:00:00Z' }), '5 h left'],
    [token({ expiresAt: '2026-12-18T00:00:00Z' }), 'Expired'],
    [token({ status: 'expired' }), 'Expired'],
    [token({ status: 'revoked' }), 'Revoked'],
  ])('%#', (t, want) => {
    expect(lifeText(t, now)).toBe(want)
  })
})
