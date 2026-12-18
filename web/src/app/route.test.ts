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
  it('falls back to the runs list', () => {
    expect(parseRoute('', 'a/b')).toEqual({ name: 'runs', repo: 'a/b' })
    expect(parseRoute('#/run/o/r/x', 'a/b')).toEqual({ name: 'runs', repo: 'a/b' })
  })
  it('round-trips', () => {
    const r = { name: 'run', repo: 'o/r', id: 5, attempt: 1 } as const
    expect(parseRoute(href(r), '')).toEqual(r)
  })
})
