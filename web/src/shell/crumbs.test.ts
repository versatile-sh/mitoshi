import { describe, expect, it } from 'vite-plus/test'
import { href, type Route } from '../app/route'
import { crumbsOf, pageName, type CrumbContext } from './crumbs'

const run = { runName: 'Fix the cache key' }

const linked = (route: Route): string[] =>
  crumbsOf(route, run).flatMap((c) => (c.href === undefined ? [] : [c.href]))

const labels = (route: Route, ctx: CrumbContext = {}): string[] => crumbsOf(route, ctx).map((c) => c.label)

describe('pageName', () => {
  it('is the name of a page of the menu', () => {
    expect(pageName(crumbsOf({ name: 'repos' }, {}))).toBe('Repositories')
  })

  it('goes from the most specific crumb to the least', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    expect(pageName(crumbsOf(route, run))).toBe('Fix the cache key · r')
  })

  it('says which view is open, though the bar shows the name they share', () => {
    const crumbs = crumbsOf({ name: 'queue', only: 'o/r' }, {})
    expect(crumbs.map((c) => c.label)).toEqual(['Performance'])
    expect(pageName(crumbs)).toBe('Queue · Performance')
    expect(pageName(crumbsOf({ name: 'runs' }, {}))).toBe('Runs')
  })

  it('is Settings on every section of it, because the tabs under it name the section', () => {
    const sections = ['general', 'integrations', 'audit'] as const
    for (const tab of sections) expect(pageName(crumbsOf({ name: 'settings', tab }, {}))).toBe('Settings')
  })
})

describe('crumbsOf', () => {
  it('leads from a repository back to the list, and leaves the open tab to the strip under it', () => {
    expect(labels({ name: 'repo', repo: 'o/r', tab: 'trends' })).toEqual(['Repositories', 'r'])
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'overview' })).toEqual(['/repos'])
  })

  it('names a pull request by its number and, once it is read, by its title', () => {
    const route: Route = { name: 'pr', repo: 'o/r', number: 4 }
    expect(labels(route)).toEqual(['r', 'Pull requests', '#4'])
    expect(labels(route, { prTitle: 'Speed up the shards' }).at(-1)).toBe('#4 Speed up the shards')
  })

  it('is one name on a page of the menu, which already says where it is', () => {
    const routes: Route[] = [{ name: 'overview' }, { name: 'repos' }, { name: 'prs' }, { name: 'local' }]
    for (const route of routes) expect(crumbsOf(route, {})).toHaveLength(1)
    expect(crumbsOf({ name: 'overview' }, {})[0]?.label).toBe('Home')
  })

  it('starts with the repository on a page inside of one', () => {
    const routes: Route[] = [
      { name: 'run', repo: 'o/r', id: 9, attempt: 0 },
      { name: 'pr', repo: 'o/r', number: 4 },
    ]
    for (const route of routes) expect(crumbsOf(route, {})[0]).toMatchObject({ label: 'r', owner: 'o/' })
  })

  it('names the run crumb after the loaded run, and plainly while it loads', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
    const label = (c: { runName?: string }) => crumbsOf(route, c).find((crumb) => crumb.key === 'run')?.label
    expect(label({ runName: 'Fix the cache key' })).toBe('Fix the cache key')
    expect(label({})).toBe('Run')
  })

  it('has a short name for a phone, where the page shows the whole one under the bar', () => {
    const opened = crumbsOf({ name: 'run', repo: 'o/r', id: 9, attempt: 0 }, run)
    const pull = crumbsOf({ name: 'pr', repo: 'o/r', number: 4 }, { prTitle: 'Add a cache' })
    expect(opened.at(-1)).toMatchObject({ label: 'Fix the cache key', short: 'Run' })
    expect(pull.at(-1)).toMatchObject({ label: '#4 Add a cache', short: '#4' })
  })

  it('says the same with a job open as without, so opening one never moves the bar', () => {
    const route: Route = { name: 'run', repo: 'o/r', id: 9, attempt: 0 }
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
      { name: 'e2e', only: 'o/r' },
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
    expect(labels(route, run)).toEqual(['r', 'Fix the cache key', 'Replay'])
    expect(linked(route)).toEqual(['/r/o/r', '/run/o/r/9/1'])
  })

  it('leads from the history of a test back to the tests of its repository', () => {
    expect(linked({ name: 'e2e', repo: 'o/r', test: 'ab12' })).toContain('/tests?tab=tests&var-repo=o/r')
    expect(labels({ name: 'e2e', only: 'o/r' })).toEqual(['Tests'])
  })

  it('keeps the repository crumb a link on its own overview tab when the repository page is not the current one', () => {
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'runs' })).toContain('/r/o/r')
    expect(linked({ name: 'repo', repo: 'o/r', tab: 'overview' })).not.toContain('/r/o/r')
  })
})
