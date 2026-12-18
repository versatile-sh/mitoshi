import { describe, expect, it } from 'vite-plus/test'
import { navIdOf, navRoute, sectionOf, visibleSections } from './nav'
import { isSectionOpen } from './sections'

describe('nav', () => {
  it('maps the alerting routes to one entry', () => {
    expect(navIdOf({ name: 'rules' })).toBe('alerting')
    expect(navIdOf({ name: 'sinks' })).toBe('alerting')
    expect(navRoute('alerting', '')).toEqual({ name: 'rules' })
  })

  it('keeps Settings out of the navigation groups', () => {
    expect(sectionOf('settings')).toBeUndefined()
    expect(visibleSections(false).some((s) => s.id === 'admin')).toBe(false)
    expect(
      visibleSections(true)
        .find((s) => s.id === 'admin')
        ?.items.map((i) => i.id),
    ).toEqual(['access', 'audit'])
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
