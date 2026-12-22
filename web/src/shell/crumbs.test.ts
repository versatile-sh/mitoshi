import { describe, expect, it } from 'vite-plus/test'
import { href, type Route } from '../app/route'
import { crumbsOf, pageName } from './crumbs'

const ctx = { workspace: 'Demo workspace' }

const linked = (route: Route): string[] =>
  crumbsOf(route, ctx).flatMap((c) => (c.href === undefined ? [] : [c.href]))

describe('pageName', () => {
  it('names the page without the workspace crumb', () => {
    expect(pageName(crumbsOf({ name: 'repos' }, ctx))).toBe('Repositories')
  })

  it('goes from the most specific crumb to the least', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    expect(pageName(crumbsOf(route, { ...ctx, runName: 'Fix the cache key' }))).toBe('Fix the cache key · r')
  })

  it('names a settings section under Settings', () => {
    expect(pageName(crumbsOf({ name: 'settings', tab: 'audit' }, ctx))).toBe('Audit log · Settings')
  })
})

describe('crumbsOf', () => {
  it('names the workspace the same way on every page', () => {
    const routes: Route[] = [
      { name: 'overview' },
      { name: 'repos' },
      { name: 'prs' },
      { name: 'local' },
      { name: 'run', repo: 'o/r', id: 9, attempt: 0 },
    ]
    for (const route of routes) expect(crumbsOf(route, ctx)[0]?.label).toBe('Demo workspace')
  })

  it('links the workspace crumb of a page below Home to Home', () => {
    expect(linked({ name: 'repos' })).toEqual(['#/'])
  })

  it('names the run crumb after the loaded run, and plainly while it loads', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    const label = (c: { runName?: string }) =>
      crumbsOf(route, { ...ctx, ...c }).find((crumb) => crumb.key === 'run')?.label
    expect(label({ runName: 'Fix the cache key' })).toBe('Fix the cache key')
    expect(label({})).toBe('Run')
  })

  it('says the same with a job open as without, so opening one never moves the bar', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    const run = { runName: 'Fix the cache key' }
    expect(crumbsOf({ ...route, tab: 'jobs', job: 3 }, run)).toEqual(crumbsOf(route, run))
  })

  it('leaves the workspace crumb of Home without a link, because it would open the page already open', () => {
    const crumbs = crumbsOf({ name: 'overview' }, ctx)
    expect(crumbs.map((c) => c.label)).toEqual(['Demo workspace', 'Home'])
    expect(crumbs.every((c) => c.href === undefined)).toBe(true)
  })

  it('never links a crumb to the address of the page it is on', () => {
    const routes: Route[] = [
      { name: 'overview' },
      { name: 'repos' },
      { name: 'repo', repo: 'o/r', tab: 'overview' },
      { name: 'repo', repo: 'o/r', tab: 'runs' },
      { name: 'run', repo: 'o/r', id: 9, attempt: 0 },
      { name: 'run', repo: 'o/r', id: 9, attempt: 0, job: 3 },
      { name: 'pr', repo: 'o/r', number: 4 },
      { name: 'settings' },
      { name: 'settings', tab: 'general' },
      { name: 'runs', repo: 'o/r' },
      { name: 'e2e' },
      { name: 'e2e', repo: 'o/r' },
      { name: 'e2e', repo: 'o/r', test: 'ab12' },
    ]
    for (const route of routes) expect(linked(route)).not.toContain(href(route))
  })

  it('puts the replay of a test under its run', () => {
    const route: Route = {
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'tests',
      tests: { test: 'ab12', replay: { step: 3 } },
    }
    expect(crumbsOf(route, { ...ctx, runName: 'Fix the cache key' }).map((c) => c.label)).toEqual([
      'Demo workspace',
      'r',
      'Fix the cache key',
      'Replay',
    ])
    expect(linked(route)).toEqual(['#/', '#/r/o/r', '#/run/o/r/9/1'])
  })

  it('leads from the history of a test back to the tests of its repository', () => {
    expect(linked({ name: 'e2e', repo: 'o/r', test: 'ab12' })).toContain('#/tests/results/o/r?tab=tests')
    expect(crumbsOf({ name: 'e2e' }, ctx).map((c) => c.label)).toEqual(['Demo workspace', 'Test results'])
  })

  it('keeps the repository crumb a link on its own overview tab when the repository page is not the current one', () => {
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'runs' })).toContain('#/r/o/r')
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'overview' })).not.toContain('#/r/o/r')
  })
})
