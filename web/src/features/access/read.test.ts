import { describe, expect, it } from 'vite-plus/test'
import { conditionsOf, readPolicy } from './read'

describe('conditionsOf', () => {
  it.each([
    ['not an object', 7, []],
    [
      'drops empty lists and non string values',
      { roles: [], groups: ['a', 3] },
      [{ label: 'groups', values: ['a'] }],
    ],
    ['spaces the key', { not_groups: ['x'] }, [{ label: 'not groups', values: ['x'] }]],
  ])('%s', (_name, input, want) => {
    expect(conditionsOf(input)).toEqual(want)
  })
})

describe('readPolicy', () => {
  it.each([
    ['null for junk', 'x'],
    ['null for an empty body', {}],
  ])('%s', (_name, body) => {
    expect(readPolicy(body)).toBeNull()
  })

  it('reads roles and rules and skips rules without a valid effect', () => {
    const policy = readPolicy({
      roles: { viewer: ['read_runs'], auditor: ['admin_audit'] },
      rules: [
        { id: 'a', effect: 'deny', subject: { not_groups: ['platform'] }, resource: { repos: ['infra-*'] } },
        { id: 'b', effect: 'maybe' },
        { effect: 'allow', actions: ['read_runs'] },
      ],
    })
    expect(policy?.roles).toEqual([
      { name: 'viewer', actions: ['read_runs'] },
      { name: 'auditor', actions: ['admin_audit'] },
    ])
    expect(policy?.rules.map((r) => r.id)).toEqual(['a', 'rule-3'])
    expect(policy?.rules[0]?.subject).toEqual([{ label: 'not groups', values: ['platform'] }])
    expect(policy?.rules[1]?.actions).toEqual(['read_runs'])
  })
})
