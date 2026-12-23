import { describe, expect, it } from 'vite-plus/test'
import { checkBody, checkMissing, readCheck, readPolicyView, rulesNamed, type CheckInput } from './governance'

describe('readPolicyView', () => {
  it('merges roles with what they grant and describes rule conditions', () => {
    const v = readPolicyView({
      version: 1,
      roles: { admin: ['platform'] },
      grants: { admin: ['read_runs', 'admin_audit'], auditor: ['admin_audit'] },
      rules: [
        {
          id: 'r1',
          effect: 'deny',
          subject: { not_groups: ['x'], claims: { dept: ['a', 'b'] } },
          resource: { repos: ['infra-*'] },
        },
      ],
    })
    expect(v?.roles.map((r) => r.name)).toEqual(['admin', 'auditor'])
    expect(v?.roles[0]).toMatchObject({ groups: ['platform'], grants: ['read_runs', 'admin_audit'] })
    expect(v?.rules[0]).toMatchObject({
      effect: 'deny',
      who: ['Not in group x', 'dept is a or b'],
      where: ['Named infra-*'],
    })
  })

  it('refuses a body without rules', () => {
    expect(readPolicyView({ roles: {} })).toBeNull()
  })
})

describe('rulesNamed', () => {
  it('keeps the place of a rule in the file when others are filtered out', () => {
    const v = readPolicyView({
      rules: [
        { id: 'infra', effect: 'deny' },
        { id: 'team', effect: 'allow', subject: { roles: ['maintainer'] }, resource: { owners: ['acme'] } },
      ],
    })
    const rules = v?.rules ?? []
    expect(rulesNamed(rules, '').map((r) => r.at)).toEqual([1, 2])
    expect(rulesNamed(rules, 'acme MAINTAINER').map((r) => [r.rule.id, r.at])).toEqual([['team', 2]])
    expect(rulesNamed(rules, 'acme deny')).toEqual([])
  })
})

const asked: CheckInput = {
  login: ' ana ',
  email: '',
  groups: 'a, b,,',
  action: 'export',
  repo: ' o/web ',
  topics: 'x',
  visibility: 'private',
}

describe('policy check', () => {
  it('builds the request from comma separated form values', () => {
    expect(checkBody(asked)).toEqual({
      subject: { login: 'ana', email: '', groups: ['a', 'b'] },
      action: 'export',
      resource: { owner: 'o', name: 'web', topics: ['x'], visibility: 'private' },
    })
  })

  it('asks for a person and for a whole repository name first', () => {
    expect(checkMissing(asked)).toBe('')
    expect(checkMissing({ ...asked, login: ' ', groups: '' })).toContain('who')
    expect(checkMissing({ ...asked, repo: 'web' })).toContain('repository')
    expect(checkMissing({ ...asked, repo: 'o/web/x' })).toContain('repository')
  })

  it('reads the decision', () => {
    expect(readCheck({ allow: true, rule: 'r1', reason: 'allowed by rule', roles: ['admin'] })).toEqual({
      allow: true,
      rule: 'r1',
      reason: 'allowed by rule',
      roles: ['admin'],
    })
    expect(readCheck({ allow: false, rule: 'default-deny' })?.roles).toEqual([])
    expect(readCheck('x')).toBeNull()
  })
})
