import { describe, expect, it } from 'vite-plus/test'
import { allNavItems, navIdOf, navRoute, sectionOf, visibleSections } from './nav'
import { isSectionOpen } from './sections'

const adminIds = (isAdmin: boolean) =>
  visibleSections(isAdmin)
    .find((s) => s.id === 'admin')
    ?.items.map((i) => i.id)

describe('nav', () => {
  it('maps the alerting routes to one entry', () => {
    expect(navIdOf({ name: 'rules' })).toBe('alerting')
    expect(navIdOf({ name: 'sinks' })).toBe('alerting')
    expect(navRoute('alerting', '')).toEqual({ name: 'alerting' })
  })

  it('keeps Settings out of the navigation groups', () => {
    expect(sectionOf('settings')).toBeUndefined()
    expect(allNavItems.some((i) => i.id === 'settings')).toBe(true)
    expect(adminIds(false)).toEqual(['integrations'])
    expect(adminIds(true)).toEqual(['access', 'audit', 'policy', 'compliance', 'integrations'])
  })

  it('finds the section of an item', () => {
    expect(sectionOf('runs')).toBe('observe')
    expect(sectionOf('alerting')).toBe('analyze')
  })
})

describe('isSectionOpen', () => {
  it('collapses Administration by default and opens the rest', () => {
    expect(isSectionOpen({}, 'admin', undefined)).toBe(false)
    expect(isSectionOpen({}, 'observe', undefined)).toBe(true)
  })

  it('follows the saved choice', () => {
    expect(isSectionOpen({ admin: true }, 'admin', undefined)).toBe(true)
    expect(isSectionOpen({ observe: false }, 'observe', undefined)).toBe(false)
  })

  it('always opens the section of the active page', () => {
    expect(isSectionOpen({ admin: false }, 'admin', 'admin')).toBe(true)
  })
})
