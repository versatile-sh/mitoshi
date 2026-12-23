import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute, type Route } from '../app/route'
import {
  navEntryOf,
  navGroups,
  navIdOf,
  navPageOf,
  navPages,
  navRoute,
  navSwitchOf,
  settingsItem,
} from './nav'

const entries = navGroups.flatMap((g) => g.items)

describe('the menu', () => {
  it('stays short enough to read at a glance', () => {
    expect(entries.length).toBeLessThanOrEqual(10)
  })

  it('gives every entry an icon of its own, so the collapsed rail can be read by shape', () => {
    const icons = [...entries, settingsItem].map((i) => i.icon)
    expect(new Set(icons).size).toBe(icons.length)
  })

  it('keeps Settings out of the groups', () => {
    expect(entries.some((i) => i.id === 'settings')).toBe(false)
    expect(navIdOf({ name: 'settings', tab: 'audit' })).toBe('settings')
    expect(navIdOf({ name: 'settings', tab: 'integrations' })).toBe('settings')
  })

  it('maps the alerting routes to one entry', () => {
    expect(navIdOf({ name: 'rules' })).toBe('alerting')
    expect(navIdOf({ name: 'sinks' })).toBe('alerting')
    expect(navRoute('alerting')).toEqual({ name: 'alerting' })
  })

  it('opens the fleet failures list, not a repository, for Failures', () => {
    expect(navRoute('failures')).toEqual({ name: 'failures' })
    expect(navIdOf({ name: 'failures' })).toBe('failures')
  })

  it('opens the picker, not a repository, for the pages that need one', () => {
    expect(navRoute('insights')).toEqual({ name: 'pick', tab: 'insights' })
    expect(navIdOf({ name: 'pick', tab: 'logs' })).toBe('logs')
  })

  it('marks the entry of a page that is one of its views', () => {
    const under: [Route, string][] = [
      [{ name: 'local' }, 'runs'],
      [{ name: 'run', repo: 'o/r', id: 1, attempt: 0 }, 'runs'],
      [{ name: 'e2e', repo: 'o/r', test: 'ab12' }, 'tests'],
      [{ name: 'flaky', only: 'o/r' }, 'tests'],
      [{ name: 'profile' }, 'tests'],
      [{ name: 'trends' }, 'performance'],
      [{ name: 'delivery', only: 'o/r' }, 'performance'],
      [{ name: 'tuning', tab: 'what-if' }, 'performance'],
      [{ name: 'tuning', tab: 'waste' }, 'performance'],
      [{ name: 'repo', repo: 'o/r', tab: 'trends' }, 'repos'],
      [{ name: 'repo', repo: 'o/r', tab: 'runs' }, 'repos'],
      [{ name: 'queue', only: 'o/r' }, 'performance'],
      [{ name: 'cost' }, 'performance'],
    ]
    for (const [route, id] of under) expect(navIdOf(route)).toBe(id)
  })

  it('marks no entry for an address that names no page', () => {
    expect(navIdOf({ name: 'notfound', path: '/nowhere' })).toBeNull()
  })
})

describe('the pages of the menu', () => {
  it('are all found by the search, each under its own name', () => {
    const names = navPages.map((p) => p.label)
    expect(new Set(names).size).toBe(names.length)
    for (const name of [
      'Local runs',
      'Test results',
      'Flaky tests',
      'Test speed',
      'Interface',
      'What to change',
      'Queue',
      'Runners',
      'Caches',
      'Waste',
      'Cost',
      'Delivery',
    ])
      expect(names).toContain(name)
  })

  it('have these addresses', () => {
    const known = [
      '',
      'repos',
      'prs',
      'runs',
      'local',
      'insights',
      'failures',
      'tests',
      'tests/flaky',
      'tests/speed',
      'tests/interface',
      'logs',
      'trends',
      'queue',
      'cost',
      'delivery',
      'tuning',
      'tuning?tab=runners',
      'tuning?tab=storage',
      'tuning?tab=waste',
      'alerting/rules',
      'settings',
    ]
    const now = navPages.map((p) => href(navRoute(p.id)))
    expect(now.toSorted()).toEqual(known.map((path) => `/${path}`).toSorted())
    for (const at of now) expect(parseRoute(at).name).not.toBe('notfound')
  })

  it('name the page on screen, not the entry it is behind', () => {
    expect(navPageOf({ name: 'flaky' })?.label).toBe('Flaky tests')
    expect(navPageOf({ name: 'cost' })?.label).toBe('Cost')
    expect(navPageOf({ name: 'tuning', tab: 'runners' })?.label).toBe('Runners')
  })

  it('know the entry they are a view of, when they are one', () => {
    expect(navEntryOf({ name: 'tuning', tab: 'waste' })?.label).toBe('Performance')
    expect(navEntryOf({ name: 'flaky' })?.label).toBe('Tests')
    expect(navEntryOf({ name: 'failures' })).toBeUndefined()
  })
})

describe('navSwitchOf', () => {
  it('offers the pages that share the entry, with the open one picked', () => {
    const s = navSwitchOf({ name: 'queue' })
    expect(s?.title).toBe('Performance')
    expect(s?.value).toBe('queue')
    expect(s?.views.map((v) => v.label)).toEqual([
      'What to change',
      'Trends',
      'Queue',
      'Runners',
      'Caches',
      'Waste',
      'Cost',
      'Delivery',
    ])
  })

  it('opens Performance on what to change first', () => {
    expect(navRoute('performance')).toEqual({ name: 'tuning' })
    expect(navSwitchOf({ name: 'tuning' })?.value).toBe('tuning')
  })

  it('keeps the view a change is tried in under the page it was opened from', () => {
    expect(navSwitchOf({ name: 'tuning', tab: 'what-if', only: 'o/r', workflow: 'ci' })?.value).toBe('tuning')
    expect(navSwitchOf({ name: 'tuning', tab: 'waste' })?.value).toBe('waste')
  })

  it('leaves the filters to the part of the address that every page has in common', () => {
    const s = navSwitchOf({ name: 'trends', only: 'o/r', workflow: 'ci' })
    expect(s?.views.map((v) => href(v.route))).toEqual([
      '/tuning',
      '/trends',
      '/queue',
      '/tuning?tab=runners',
      '/tuning?tab=storage',
      '/tuning?tab=waste',
      '/cost',
      '/delivery',
    ])
  })

  it('names the pages of the tests by what they show', () => {
    const s = navSwitchOf({ name: 'flaky', only: 'o/r' })
    expect(s?.views.map((v) => href(v.route))).toEqual([
      '/tests',
      '/tests/flaky',
      '/tests/speed',
      '/tests/interface',
    ])
    expect(s?.views.map((v) => v.label)).toEqual(['Results', 'Flaky', 'Speed', 'Interface'])
  })

  it('is absent where there is nothing to switch to', () => {
    const alone: Route[] = [
      { name: 'overview' },
      { name: 'failures' },
      { name: 'run', repo: 'o/r', id: 1, attempt: 0 },
      { name: 'repo', repo: 'o/r', tab: 'trends' },
      { name: 'e2e', repo: 'o/r', test: 'ab12' },
    ]
    for (const route of alone) expect(navSwitchOf(route)).toBeNull()
  })
})
