import { describe, expect, it } from 'vite-plus/test'
import { bindingToWire, readAccess, readResolution } from './read'
import type { BindingRow } from './types'

const doc = {
  providers: [{ id: 'github', kind: 'github', display_name: 'GitHub', login_url: '/auth/login/github' }],
  bindings: [
    { provider: 'github', github_team: 'acme/platform', role: 'admin' },
    { provider: 'okta', group: 'eng', role: 'maintainer', repos: 'acme/*' },
    { provider: 'okta', role: 'viewer' },
  ],
  users: [
    {
      login: 'alice',
      provider: 'github',
      roles: ['admin'],
      grants: [{ role: 'admin', source: 'binding 1: github_team=acme/platform' }],
      since: '2026-12-18T10:00:00Z',
    },
    { email: 'nobody@acme.com' },
  ],
  role_names: ['viewer', 'admin'],
  editable: true,
  persistent: false,
  version: 3,
}

describe('readAccess', () => {
  it('reads providers, bindings and users and drops what is malformed', () => {
    const got = readAccess(doc)
    expect(got?.providers[0]).toEqual({
      id: 'github',
      kind: 'github',
      name: 'GitHub',
      url: '/auth/login/github',
    })
    expect(got?.bindings).toEqual([
      {
        provider: 'github',
        kind: 'github_team',
        value: 'acme/platform',
        role: 'admin',
        repos: [],
        withoutGitHub: false,
      },
      {
        provider: 'okta',
        kind: 'group',
        value: 'eng',
        role: 'maintainer',
        repos: ['acme/*'],
        withoutGitHub: false,
      },
    ])
    expect(got?.users).toHaveLength(1)
    expect(got?.users[0]?.grants[0]?.source).toContain('github_team')
    expect(got?.editable).toBe(true)
    expect(got?.persistent).toBe(false)
    expect(got?.version).toBe(3)
    expect(got?.policy).toBeNull()
  })
  it('reads who needs no GitHub account, and sends it back as it came', () => {
    const open = { provider: 'okta', group: 'qa', role: 'viewer', repos: ['acme/site'], without_github: true }
    const got = readAccess({
      ...doc,
      app_reads: true,
      bindings: [open, { ...open, without_github: 'yes' }],
      users: [{ sub: '00u1', provider: 'okta', without_github: true, grants: [{ ...open, source: 'b' }] }],
    })
    expect(got?.appReads).toBe(true)
    expect(got?.bindings.map((b) => b.withoutGitHub)).toEqual([true, false])
    expect(got?.users[0]).toMatchObject({ withoutGitHub: true, grants: [{ withoutGitHub: true }] })
    expect(got?.bindings.map(bindingToWire)[0]).toEqual(open)
  })
  it.each([['text'], [null], [{ bindings: [] }]])('is null for %j', (body) => {
    expect(readAccess(body)).toBeNull()
  })
})

describe('bindingToWire', () => {
  it('sends exactly one condition key and omits empty repos', () => {
    const row: BindingRow = {
      provider: 'okta',
      kind: 'email_domain',
      value: ' acme.com ',
      role: 'viewer',
      repos: [],
      withoutGitHub: false,
    }
    expect(bindingToWire(row)).toEqual({ provider: 'okta', email_domain: 'acme.com', role: 'viewer' })
    expect(bindingToWire({ ...row, kind: 'group', value: 'eng', repos: ['acme/*'] })).toEqual({
      provider: 'okta',
      group: 'eng',
      role: 'viewer',
      repos: ['acme/*'],
    })
  })
})

describe('readResolution', () => {
  it('reads the dry run with its decisions', () => {
    const got = readResolution({
      grants: [{ role: 'viewer', source: 'binding 2: github_org=acme', repos: ['acme/*'] }],
      roles: ['viewer'],
      access: true,
      decisions: [{ action: 'read_runs', allow: true, rule: 'binding-viewer' }, { nope: 1 }],
      note: 'policy only',
    })
    expect(got?.access).toBe(true)
    expect(got?.decisions).toEqual([{ action: 'read_runs', allow: true, rule: 'binding-viewer' }])
    expect(got?.grants[0]?.repos).toEqual(['acme/*'])
  })
  it('is null without grants', () => {
    expect(readResolution({ roles: [] })).toBeNull()
  })
})
