import { describe, expect, it } from 'vite-plus/test'
import { href, type Route } from '../app/route'
import { crumbsOf, pageName, type CrumbContext } from './crumbs'

const linked = (route: Route): string[] =>
  crumbsOf(route, {}).flatMap((c) => (c.href === undefined ? [] : [c.href]))

const labels = (route: Route, ctx: CrumbContext = {}): string[] => crumbsOf(route, ctx).map((c) => c.label)

describe('pageName', () => {
  it('names the page', () => {
    expect(pageName(crumbsOf({ name: 'repos' }, {}))).toBe('Repositories')
  })

  it('goes from the most specific crumb to the least', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    expect(pageName(crumbsOf(route, { runName: 'Fix the cache key' }))).toBe('Fix the cache key · r')
  })

  it('names a settings section under Settings', () => {
    expect(pageName(crumbsOf({ name: 'settings', tab: 'audit' }, {}))).toBe('Audit log · Settings')
  })
})

describe('crumbsOf', () => {
  it('leads from a repository back to the list, and leaves the open tab to the strip under it', () => {
    expect(labels({ name: 'repo', repo: 'o/r', tab: 'trends' })).toEqual(['Repositories', 'r'])
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'overview' })).toEqual(['#/repos'])
  })

  it('names a pull request by its number and, once it is read, by its title', () => {
    const route: Route = { name: 'pr', repo: 'o/r', number: 4 }
    expect(labels(route)).toEqual(['r', 'Pull requests', '#4'])
    expect(labels(route, { prTitle: 'Speed up the shards' }).at(-1)).toBe('#4 Speed up the shards')
  })

  it('names the run crumb after the loaded run, and plainly while it loads', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    const label = (c: { runName?: string }) => crumbsOf(route, c).find((crumb) => crumb.key === 'run')?.label
    expect(label({ runName: 'Fix the cache key' })).toBe('Fix the cache key')
    expect(label({})).toBe('Run')
  })

  it('says the same with a job open as without, so opening one never moves the bar', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    const run = { runName: 'Fix the cache key' }
    expect(crumbsOf({ ...route, tab: 'jobs', job: 3 }, run)).toEqual(crumbsOf(route, run))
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
    expect(labels(route, { runName: 'Fix the cache key' })).toEqual(['r', 'Fix the cache key', 'Replay'])
    expect(linked(route)).toEqual(['#/r/o/r', '#/run/o/r/9/1'])
  })

  it('leads from the history of a test back to the tests of its repository', () => {
    expect(linked({ name: 'e2e', repo: 'o/r', test: 'ab12' })).toContain('#/tests/results/o/r?tab=tests')
    expect(labels({ name: 'e2e' })).toEqual(['Test results'])
  })

  it('keeps the repository crumb a link on its own overview tab when the repository page is not the current one', () => {
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'runs' })).toContain('#/r/o/r')
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'overview' })).not.toContain('#/r/o/r')
  })
})
