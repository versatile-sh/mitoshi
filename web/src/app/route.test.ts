import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute } from './route'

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
  it('opens the overview by default', () => {
    expect(parseRoute('', 'a/b')).toEqual({ name: 'overview' })
    expect(parseRoute('#/', 'a/b')).toEqual({ name: 'overview' })
    expect(parseRoute('#/run/o/r/x', 'a/b')).toEqual({ name: 'overview' })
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
  it('round-trips', () => {
    const r = { name: 'run', repo: 'o/r', id: 5, attempt: 1 } as const
    expect(parseRoute(href(r), '')).toEqual(r)
    const pr = { name: 'pr', repo: 'o/r', number: 3 } as const
    expect(parseRoute(href(pr), '')).toEqual(pr)
    expect(parseRoute(href({ name: 'overview' }), 'x')).toEqual({ name: 'overview' })
  })
})
