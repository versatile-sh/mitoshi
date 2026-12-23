import { describe, expect, it } from 'vite-plus/test'
import { GLOSSARY } from './glossary'
import { repoTabs, settingsSections } from '../../app/route'
import { helpKeyOf, PAGE_HELP } from './pageHelp'

describe('help content', () => {
  it('explains every page with at least one panel', () => {
    for (const [name, help] of Object.entries(PAGE_HELP)) {
      expect(help.title, name).not.toBe('')
      expect(help.panels.length, name).toBeGreaterThan(0)
    }
  })

  it('offers a tour only on Home and the run page', () => {
    const toured = Object.entries(PAGE_HELP)
      .filter(([, h]) => h.tour !== undefined)
      .map(([name]) => name)
    expect(toured.toSorted()).toEqual(['overview', 'run'])
  })

  it('defines the six terms every reader asks about', () => {
    const names = GLOSSARY.map((t) => t.term.toLowerCase())
    for (const want of [
      'shard imbalance',
      'longest path',
      'saturation',
      'queue time',
      'only reports other jobs',
      'flaky',
    ])
      expect(names).toContain(want)
  })

  it('keeps the glossary sorted and free of duplicates', () => {
    const names = GLOSSARY.map((t) => t.term)
    expect(new Set(names).size).toBe(names.length)
    expect(names).toEqual(names.toSorted((a, b) => a.localeCompare(b)))
  })

  it('explains every repository tab and the alerting page', () => {
    for (const tab of repoTabs)
      expect(PAGE_HELP[helpKeyOf({ name: 'repo', repo: 'o/r', tab })].title, tab).not.toBe('')
    expect(helpKeyOf({ name: 'alerting', tab: 'sinks' })).toBe('alerting')
    expect(helpKeyOf({ name: 'rules' })).toBe('alerting')
  })

  it('explains each page that is a tab of Settings under its own entry', () => {
    expect(helpKeyOf({ name: 'settings' })).toBe('settings')
    expect(helpKeyOf({ name: 'settings', tab: 'detectors' })).toBe('settings')
    for (const tab of settingsSections)
      expect(PAGE_HELP[helpKeyOf({ name: 'settings', tab })].title, tab).not.toBe('')
    expect(helpKeyOf({ name: 'settings', tab: 'audit' })).toBe('audit')
  })
})
