import { describe, expect, it } from 'vite-plus/test'
import type { Route } from '../app/route'
import { frameOf, navModeOf, readsTimeRange } from './layout'

describe('navModeOf', () => {
  it('is a drawer on a phone, folded or not', () => {
    expect(navModeOf('narrow', false)).toBe('drawer')
    expect(navModeOf('narrow', true)).toBe('drawer')
  })

  it('is the full sidebar on a wide screen until the person folds it', () => {
    expect(navModeOf('wide', false)).toBe('expanded')
    expect(navModeOf('wide', true)).toBe('rail')
  })

  it('is a rail on a middle width, whatever was chosen', () => {
    expect(navModeOf('mid', false)).toBe('rail')
    expect(navModeOf('mid', true)).toBe('rail')
  })
})

describe('readsTimeRange', () => {
  it('offers the range where it changes what is shown', () => {
    expect(readsTimeRange({ name: 'e2e' })).toBe(true)
    expect(readsTimeRange({ name: 'e2e', repo: 'a/b', tab: 'tests' })).toBe(true)
  })

  it('offers none over the history of one test, which has its newest results whatever their date', () => {
    expect(readsTimeRange({ name: 'e2e', repo: 'a/b', test: 'ab12' })).toBe(false)
  })
})

describe('frameOf', () => {
  it('pins the fleet home to the viewport', () => {
    expect(frameOf({ name: 'overview' })).toBe('fit')
  })

  it('leaves the page of a repository to its own panels', () => {
    for (const tab of ['overview', 'runs', 'prs', 'insights', 'failures', 'logs', 'trends'] as const)
      expect(frameOf({ name: 'repo', repo: 'a/b', tab })).toBe('flow')
  })

  it('flows on every other route', () => {
    const routes: Route[] = [
      { name: 'repos' },
      { name: 'run', repo: 'a/b', id: 1, attempt: 0 },
      { name: 'pr', repo: 'a/b', number: 1 },
      { name: 'local' },
      { name: 'alerting' },
      { name: 'settings' },
      { name: 'login' },
    ]
    for (const route of routes) expect(frameOf(route)).toBe('flow')
  })
})
