import { describe, expect, it } from 'vite-plus/test'
import { allNavItems, navIdOf, navRoute, navSections, sectionOf } from './nav'
import { isSectionOpen } from './sections'

describe('nav', () => {
  it('gives every entry an icon of its own, so the collapsed rail can be read by shape', () => {
    const icons = allNavItems.map((i) => i.icon)
    expect(new Set(icons).size).toBe(icons.length)
  })

  it('maps the alerting routes to one entry', () => {
    expect(navIdOf({ name: 'rules' })).toBe('alerting')
    expect(navIdOf({ name: 'sinks' })).toBe('alerting')
    expect(navRoute('alerting')).toEqual({ name: 'alerting' })
  })

  it('keeps Settings out of the navigation groups', () => {
    expect(sectionOf('settings')).toBeUndefined()
    expect(allNavItems.some((i) => i.id === 'settings')).toBe(true)
  })

  it('has no Administration group: its pages are tabs of Settings', () => {
    expect(navSections.some((s) => s.id === 'admin')).toBe(false)
    expect(navIdOf({ name: 'settings', tab: 'audit' })).toBe('settings')
    expect(navIdOf({ name: 'settings', tab: 'integrations' })).toBe('settings')
  })

  it('opens the fleet failures list, not a repository, for Failures', () => {
    expect(navRoute('failures')).toEqual({ name: 'failures' })
    expect(navIdOf({ name: 'failures' })).toBe('failures')
  })

  it('opens the picker, not a repository, for the pages that need one', () => {
    expect(navRoute('insights')).toEqual({ name: 'pick', tab: 'insights' })
    expect(navIdOf({ name: 'pick', tab: 'logs' })).toBe('logs')
  })

  it('lists the test profile under Analyze', () => {
    expect(sectionOf('profile')).toBe('analyze')
    expect(navRoute('profile')).toEqual({ name: 'profile' })
    expect(navIdOf({ name: 'profile', repo: 'o/r' })).toBe('profile')
  })

  it('lists the flaky tests under Analyze and opens the organization-wide page', () => {
    expect(sectionOf('flaky')).toBe('analyze')
    expect(navRoute('flaky')).toEqual({ name: 'flaky' })
    expect(navIdOf({ name: 'flaky', repo: 'o/r' })).toBe('flaky')
  })

  it('lists the end-to-end tests under Analyze and opens every repository', () => {
    expect(sectionOf('e2e')).toBe('analyze')
    expect(navRoute('e2e')).toEqual({ name: 'e2e' })
    expect(navIdOf({ name: 'e2e', repo: 'o/r', test: 'ab12' })).toBe('e2e')
  })

  it('puts queue time in the fleet views, not behind the repository picker', () => {
    expect(navRoute('queue')).toEqual({ name: 'queue' })
    expect(navIdOf({ name: 'queue', only: 'o/r' })).toBe('queue')
    expect(sectionOf('queue')).toBe('analyze')
  })

  it('finds the section of an item', () => {
    expect(sectionOf('runs')).toBe('observe')
    expect(sectionOf('alerting')).toBe('analyze')
  })
})

describe('isSectionOpen', () => {
  it('opens every section by default', () => {
    expect(isSectionOpen({}, 'observe', undefined)).toBe(true)
    expect(isSectionOpen({}, 'analyze', undefined)).toBe(true)
  })

  it('follows the saved choice', () => {
    expect(isSectionOpen({ observe: false }, 'observe', undefined)).toBe(false)
    expect(isSectionOpen({ observe: true }, 'observe', undefined)).toBe(true)
  })

  it('always opens the section of the active page', () => {
    expect(isSectionOpen({ observe: false }, 'observe', 'observe')).toBe(true)
  })
})
