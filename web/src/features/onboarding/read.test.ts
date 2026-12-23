import { describe, expect, it } from 'vite-plus/test'
import { readGithubStatus, repoScopeMissing, sourceLabel } from './read'

describe('readGithubStatus', () => {
  it('reads a classic token with scopes and a rate limit', () => {
    const got = readGithubStatus({
      github: {
        source: 'GH_TOKEN',
        connected: true,
        scopes: ['repo', 'workflow'],
        rate: { limit: 5000, remaining: 4990, reset: '2026-12-18T10:00:00Z' },
        token_page: 'https://github.com/settings/tokens',
      },
    })
    expect(got).toEqual({
      source: 'GH_TOKEN',
      connected: true,
      scopes: ['repo', 'workflow'],
      rate: { limit: 5000, remaining: 4990, reset: '2026-12-18T10:00:00Z' },
      noLimit: false,
      problem: '',
      tokenPage: 'https://github.com/settings/tokens',
    })
  })

  it('takes no page of a token that is not an address', () => {
    const got = readGithubStatus({ github: { source: 'none', connected: false, token_page: 'javascript:1' } })
    expect(got?.tokenPage).toBe('')
  })

  it('keeps unreported scopes as null so the UI does not say "none"', () => {
    const got = readGithubStatus({ github: { source: 'gh', connected: true, scopes: null, rate: null } })
    expect(got?.scopes).toBeNull()
    expect(got?.rate).toBeNull()
  })

  it('tells a GitHub without a limit from one whose limit is not known', () => {
    const github = { source: 'gh', connected: true, scopes: null, rate: null }
    expect(readGithubStatus({ github: { ...github, no_limit: true } })?.noLimit).toBe(true)
    expect(readGithubStatus({ github })?.noLimit).toBe(false)
  })

  it('carries the problem of a failed probe', () => {
    const got = readGithubStatus({
      github: { source: 'GITHUB_TOKEN', connected: false, problem: 'bad_credentials' },
    })
    expect(got).toMatchObject({ connected: false, problem: 'bad_credentials' })
  })

  it('returns null for a server that does not report it', () => {
    expect(readGithubStatus({})).toBeNull()
    expect(readGithubStatus(null)).toBeNull()
    expect(readGithubStatus({ github: { source: 'gh' } })).toBeNull()
  })
})

describe('sourceLabel', () => {
  it('names an environment variable, the CLI and the absence of a token', () => {
    expect(sourceLabel('GH_TOKEN')).toBe('the GH_TOKEN environment variable')
    expect(sourceLabel('gh')).toBe('the GitHub CLI, gh')
    expect(sourceLabel('none')).toBe('nowhere')
  })
})

describe('repoScopeMissing', () => {
  it('flags a classic token that cannot read repositories', () => {
    expect(repoScopeMissing(['workflow'])).toBe(true)
    expect(repoScopeMissing(['repo'])).toBe(false)
    expect(repoScopeMissing(['public_repo'])).toBe(false)
  })

  it('does not flag a token whose scopes are not reported', () => {
    expect(repoScopeMissing(null)).toBe(false)
  })
})
