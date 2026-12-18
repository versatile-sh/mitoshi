import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute, repoOf } from './route'

describe('parseRoute', () => {
  it('reads a run route', () => {
    expect(parseRoute('#/run/versatile-sh/vtc/123/2', 'a/b')).toEqual({
      name: 'run',
      repo: 'versatile-sh/vtc',
      id: 123,
      attempt: 2,
    })
  })
  it('defaults the attempt to the latest', () => {
    expect(parseRoute('#/run/o/r/9', 'a/b')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 0 })
  })
  it('reads the job of a run route from the hash query', () => {
    expect(parseRoute('#/run/o/r/9/1?job=44', '')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      job: 44,
    })
    expect(parseRoute('#/run/o/r/9?job=44', '')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 0,
      job: 44,
    })
  })
  it('drops a job that is not a positive number', () => {
    expect(parseRoute('#/run/o/r/9/1?job=x', '')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 1 })
    expect(parseRoute('#/run/o/r/9/1?job=0', '')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 1 })
  })
  it('opens the overview by default', () => {
    expect(parseRoute('', 'a/b')).toEqual({ name: 'overview' })
    expect(parseRoute('#/', 'a/b')).toEqual({ name: 'overview' })
    expect(parseRoute('#/run/o/r/x', 'a/b')).toEqual({ name: 'overview' })
    expect(parseRoute('#/nowhere', 'a/b')).toEqual({ name: 'overview' })
  })
  it('falls back to the remembered repository for runs and pull requests', () => {
    expect(parseRoute('#/runs', 'a/b')).toEqual({ name: 'runs', repo: 'a/b' })
    expect(parseRoute('#/prs', 'a/b')).toEqual({ name: 'prs', repo: 'a/b' })
  })
  it('reads pull request routes', () => {
    expect(parseRoute('#/prs/o/r', '')).toEqual({ name: 'prs', repo: 'o/r' })
    expect(parseRoute('#/pr/o/r/12', '')).toEqual({ name: 'pr', repo: 'o/r', number: 12 })
    expect(parseRoute('#/pr/o/r/x', '')).toEqual({ name: 'overview' })
  })
  it('reads the portal pages', () => {
    expect(parseRoute('#/repos', '')).toEqual({ name: 'repos' })
    expect(parseRoute('#/insights', '')).toEqual({ name: 'insights' })
    expect(parseRoute('#/failures', '')).toEqual({ name: 'failures' })
    expect(parseRoute('#/local', '')).toEqual({ name: 'local' })
    expect(parseRoute('#/settings', '')).toEqual({ name: 'settings' })
    expect(parseRoute('#/integrations', '')).toEqual({ name: 'integrations' })
    expect(parseRoute('#/admin/audit', '')).toEqual({ name: 'audit' })
    expect(parseRoute('#/admin/access', '')).toEqual({ name: 'access' })
    expect(parseRoute('#/logs', '')).toEqual({ name: 'logs' })
    expect(parseRoute('#/trends', '')).toEqual({ name: 'trends' })
    expect(parseRoute('#/alerting/rules', '')).toEqual({ name: 'rules' })
    expect(parseRoute('#/alerting/sinks', '')).toEqual({ name: 'sinks' })
    expect(parseRoute('#/alerting', '')).toEqual({ name: 'rules' })
    expect(parseRoute('#/admin', '')).toEqual({ name: 'overview' })
  })
  it('round-trips', () => {
    const run = { name: 'run', repo: 'o/r', id: 5, attempt: 1 } as const
    expect(parseRoute(href(run), '')).toEqual(run)
    const job = { name: 'run', repo: 'o/r', id: 5, attempt: 1, job: 77 } as const
    expect(parseRoute(href(job), '')).toEqual(job)
    const pr = { name: 'pr', repo: 'o/r', number: 3 } as const
    expect(parseRoute(href(pr), '')).toEqual(pr)
    for (const name of [
      'overview',
      'repos',
      'insights',
      'failures',
      'logs',
      'trends',
      'local',
      'rules',
      'sinks',
      'access',
      'audit',
      'policy',
      'compliance',
      'integrations',
      'settings',
    ] as const)
      expect(parseRoute(href({ name }), 'x')).toEqual({ name })
  })
})

describe('repoOf', () => {
  it('names the repository of a repository route only', () => {
    expect(repoOf({ name: 'runs', repo: 'o/r' })).toBe('o/r')
    expect(repoOf({ name: 'pr', repo: 'o/r', number: 1 })).toBe('o/r')
    expect(repoOf({ name: 'insights' })).toBeNull()
  })
})
