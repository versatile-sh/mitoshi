import { describe, expect, it } from 'vite-plus/test'
import { mayOpen, openingProblem } from './opening'
import type { BindingRow } from './types'

const testers: BindingRow = {
  provider: 'okta',
  kind: 'group',
  value: 'testers',
  role: 'viewer',
  repos: ['acme/site'],
  withoutGitHub: true,
}

describe('mayOpen', () => {
  it.each([
    ['a group of a company provider', 'group', 'okta', true],
    ['an email domain of a company provider', 'email_domain', 'oidc', true],
    ['a GitHub team', 'github_team', 'okta', false],
    ['a GitHub organization', 'github_org', 'okta', false],
    ['the GitHub sign-in', 'email_domain', 'github', false],
    ['no provider', 'group', '', false],
  ] as const)('%s', (_name, kind, provider, want) => {
    expect(mayOpen(kind, provider)).toBe(want)
  })
})

describe('openingProblem', () => {
  it.each([
    ['a viewer on named repositories', testers, null],
    ['a binding that needs GitHub', { ...testers, withoutGitHub: false, repos: ['acme/*'] }, null],
    ['an auditor', { ...testers, role: 'auditor', repos: [] }, null],
    ['an auditor with repositories', { ...testers, role: 'auditor' }, /Leave the repositories empty/],
    ['a maintainer', { ...testers, role: 'maintainer' }, /viewer or auditor/],
    ['no repository', { ...testers, repos: [] }, /Name each repository in full/],
    ['a glob', { ...testers, repos: ['acme/site', 'acme/*'] }, /acme\/\* is not a full name/],
    ['a name without an owner', { ...testers, repos: ['site'] }, /site is not a full name/],
  ])('%s', (_name, row, want) => {
    const got = openingProblem(row, true)
    if (want === null) expect(got).toBeNull()
    else expect(got).toMatch(want)
  })

  it('needs the GitHub App for a viewer and not for an auditor', () => {
    expect(openingProblem(testers, false)).toMatch(/github\.app_id/)
    expect(openingProblem({ ...testers, role: 'auditor', repos: [] }, false)).toBeNull()
  })
})
