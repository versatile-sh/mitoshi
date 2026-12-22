import { describe, expect, it } from 'vite-plus/test'
import { readAccountList, readIssued, readTokenList } from './read'

const token = {
  id: 't1',
  name: 'deploy',
  owner_kind: 'user',
  owner: 'alice',
  scopes: ['read', 'bogus', 'admin'],
  repos: ['acme/*'],
  hint: 'abcd',
  status: 'active',
  created_by: 'alice',
  created_at: '2026-12-19T10:00:00Z',
  expires_at: '2027-03-19T10:00:00Z',
  last_used_at: null,
  revoked_at: null,
}

describe('readTokenList', () => {
  it('reads tokens and limits, keeps only known scopes and drops malformed rows', () => {
    const got = readTokenList({
      tokens: [
        token,
        { id: 't2', status: 'weird', owner_kind: 'user' },
        'junk',
        { ...token, id: 't3', owner_kind: 'robot' },
      ],
      limits: {
        default_days: 30,
        max_days: 90,
        max_tokens: 10,
        scopes: ['read', 'ingest', 'metrics', 'admin'],
      },
    })
    expect(got?.tokens).toHaveLength(1)
    expect(got?.tokens[0]).toMatchObject({
      id: 't1',
      scopes: ['read', 'admin'],
      repos: ['acme/*'],
      lastUsedAt: null,
    })
    expect(got?.limits).toEqual({
      defaultDays: 30,
      maxDays: 90,
      maxTokens: 10,
      scopes: ['read', 'ingest', 'metrics', 'admin'],
    })
  })
  it('falls back to the built-in limits', () => {
    expect(readTokenList({ tokens: [] })?.limits).toMatchObject({
      defaultDays: 90,
      maxDays: 365,
      maxTokens: 50,
    })
  })
  it.each([['text'], [null], [{}], [{ tokens: 'x' }]])('is null for %j', (body) => {
    expect(readTokenList(body)).toBeNull()
  })
})

describe('readIssued', () => {
  it('needs the record and the secret together', () => {
    expect(readIssued({ ...token, secret: 'mts_abc' })?.secret).toBe('mts_abc')
    expect(readIssued(token)).toBeNull()
    expect(readIssued({ secret: 'mts_abc' })).toBeNull()
  })
})

describe('readAccountList', () => {
  it('reads accounts and roles and skips rows without a name or role', () => {
    const got = readAccountList({
      accounts: [
        { name: 'ci-bot', role: 'viewer', repos: ['acme/*'], description: 'nightly' },
        { name: 'x' },
      ],
      roles: ['viewer', 'admin'],
    })
    expect(got?.accounts).toEqual([
      {
        name: 'ci-bot',
        role: 'viewer',
        description: 'nightly',
        repos: ['acme/*'],
        createdBy: '',
        createdAt: '',
      },
    ])
    expect(got?.roles).toEqual(['viewer', 'admin'])
    expect(readAccountList({ accounts: 1 })).toBeNull()
  })
})
