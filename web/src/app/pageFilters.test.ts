import { describe, expect, it } from 'vite-plus/test'
import {
  filtersOf,
  followed,
  heldRepos,
  orgKey,
  readsVariables,
  repoVariableKeys,
  variablesFor,
} from './pageFilters'
import { repoTabs, routeOf, type Route } from './route'

describe('variablesFor', () => {
  it('offers the repository chip on the repositories page', () => {
    expect(variablesFor({ name: 'repos' })).toEqual(['repo'])
  })

  it.each(['overview', 'runs'] as const)(
    'offers every variable on the page %s, whose rows are runs',
    (name) => {
      expect(variablesFor({ name })).toEqual(['repo', 'workflow', 'branch', 'event', 'actor', 'ref'])
    },
  )

  it('offers the repository on the pull requests, which are narrowed by nothing else', () => {
    expect(variablesFor({ name: 'prs' })).toEqual(['repo'])
  })

  it('offers what the rows of a fleet page carry', () => {
    expect(variablesFor({ name: 'pick', tab: 'insights' })).toEqual(['repo', 'workflow'])
    expect(variablesFor({ name: 'pick', tab: 'logs' })).toEqual(['repo', 'workflow'])
    expect(variablesFor({ name: 'failures' })).toEqual(['repo', 'workflow'])
  })

  it('offers what narrows a page that shows one or all', () => {
    expect(variablesFor({ name: 'queue' })).toEqual(['repo'])
    expect(variablesFor({ name: 'trends' })).toEqual(['repo', 'workflow'])
    expect(variablesFor({ name: 'cost' })).toEqual(['repo', 'workflow', 'ref'])
    expect(variablesFor({ name: 'tuning', tab: 'storage' })).toEqual(['repo'])
  })

  it('leaves the open repository to its own header', () => {
    for (const tab of repoTabs) expect(variablesFor({ name: 'repo', repo: 'a/b', tab })).toEqual([])
  })
})

describe('orgKey', () => {
  it.each([
    '/',
    '/repos',
    '/runs',
    '/prs',
    '/failures',
    '/logs',
    '/tests',
    '/tests/flaky',
    '/queue',
    '/cost',
  ])('begins %s anew for another organization', (at) => {
    expect(orgKey(routeOf(at), 'acme')).toBe('acme')
  })

  it.each(['/settings', '/alerting', '/r/acme/web', '/run/acme/web/1/1', '/pr/acme/web/1'])(
    'leaves %s as it is, with what was typed there',
    (at) => {
      expect(orgKey(routeOf(at), 'acme')).toBeUndefined()
    },
  )
})

describe('followed', () => {
  it('is all that is picked on a page that lists the rows of several repositories', () => {
    expect(followed(['o/a', 'o/b'], false)).toEqual(['o/a', 'o/b'])
  })

  it('is the only one picked on a page that shows one or all, and nothing while several are', () => {
    expect(followed(['o/a'], true)).toEqual(['o/a'])
    expect(followed(['o/a', 'o/b'], true)).toEqual([])
    expect(followed([], true)).toEqual([])
  })
})

describe('repo header variables', () => {
  it('offers every variable but the repository', () => {
    expect(repoVariableKeys).toEqual(['workflow', 'branch', 'event', 'actor', 'ref'])
  })

  it('shows the chips only on the tabs that read them', () => {
    expect(repoTabs.filter(readsVariables)).toEqual(['runs', 'insights', 'failures', 'logs', 'trends'])
  })
})

describe('filtersOf', () => {
  it('is what the bar of the shell offers, and in an open repository what its header offers', () => {
    expect(filtersOf({ name: 'queue' })).toEqual(['repo'])
    expect(filtersOf({ name: 'runs' })).toContain('branch')
    expect(filtersOf({ name: 'repo', repo: 'a/b', tab: 'runs' })).toEqual(repoVariableKeys)
  })

  it('is nothing on a page without filters', () => {
    expect(filtersOf({ name: 'repo', repo: 'a/b', tab: 'workflows' })).toEqual([])
    expect(filtersOf({ name: 'local' })).toEqual([])
  })
})

describe('heldRepos', () => {
  it.each<[string, Route, string, string[]]>([
    ['the repository a page is of', { name: 'repo', repo: 'o/b', tab: 'runs' }, '', ['o/b']],
    [
      'that one whatever the filter says',
      { name: 'run', repo: 'o/c', id: 1, attempt: 1 },
      'var-repo=o/a',
      ['o/c'],
    ],
    ['what the filter holds', { name: 'runs' }, 'range=7d&var-repo=o/a&var-repo=o/b', ['o/a', 'o/b']],
    ['the one a page shows out of all', { name: 'flaky' }, 'var-repo=o/a', ['o/a']],
    ['nothing without a filter', { name: 'overview' }, 'range=7d', []],
    ['nothing while such a page has several', { name: 'cost' }, 'var-repo=o/a&var-repo=o/b', []],
    ['nothing where the filter does not apply', { name: 'settings' }, 'var-repo=o/a', []],
  ])('is %s', (_, route, common, held) => {
    expect(heldRepos(route, common)).toEqual(held)
  })
})
