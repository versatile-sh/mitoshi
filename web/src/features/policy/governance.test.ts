import { describe, expect, it } from 'vite-plus/test'
import { checkBody, readCheck, readPolicyView } from './governance'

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
      subject: ['not_groups: x', 'claims: dept=a|b'],
      resource: ['repos: infra-*'],
    })
  })

  it('refuses a body without rules', () => {
    expect(readPolicyView({ roles: {} })).toBeNull()
  })
})

describe('policy check', () => {
  it('builds the request from comma separated form values', () => {
    expect(
      checkBody({
        login: ' ana ',
        email: '',
        groups: 'a, b,,',
        action: 'export',
        owner: 'o',
        name: 'web',
        topics: 'x',
        visibility: 'private',
      }),
    ).toEqual({
      subject: { login: 'ana', email: '', groups: ['a', 'b'] },
      action: 'export',
      resource: { owner: 'o', name: 'web', topics: ['x'], visibility: 'private' },
    })
  })

  it('reads the decision with its matched rule', () => {
    const r = readCheck({
      allow: true,
      rule: 'r1',
      reason: 'allowed by rule',
      roles: ['admin'],
      matched: { id: 'r1', effect: 'allow' },
    })
    expect(r).toMatchObject({ allow: true, rule: 'r1', roles: ['admin'] })
    expect(r?.matched?.id).toBe('r1')
    expect(readCheck({ allow: false, rule: 'default-deny' })?.matched).toBeNull()
    expect(readCheck('x')).toBeNull()
  })
})
