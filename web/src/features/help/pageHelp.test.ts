import { describe, expect, it } from 'vite-plus/test'
import { GLOSSARY, type Term } from './glossary'
import { tuningTabs } from '../../app/performance'
import { alertingTabs, repoTabs, settingsTabs, type Route } from '../../app/route'
import { settingsTabInfos } from '../settings/tabs'
import { helpKeyOf, PAGE_HELP } from './pageHelp'

const SPECIALIST =
  /\b(shards?|matrix|medians?|means?|p\d\d|percentiles?|imbalance|unbalanced|saturat\w+|siblings?|regressions?|wall time|runner time|critical path|flip rate)\b/i

const named = (want: string) =>
  GLOSSARY.filter((t) => [t.term, t.also ?? ''].some((name) => name.toLowerCase().includes(want)))

const plain = (t: Term) => t.meaning.replace(/\([^)]*\)/g, '').replaceAll(new RegExp(t.term, 'gi'), '')

/** The pages that show every followed repository, or the ones picked in their Repository filter. */
const FLEET: Route[] = [
  { name: 'overview' },
  { name: 'repos' },
  { name: 'prs' },
  { name: 'runs' },
  { name: 'failures' },
  { name: 'pick', tab: 'insights' },
  { name: 'pick', tab: 'logs' },
  { name: 'e2e' },
  { name: 'flaky' },
  { name: 'profile' },
  { name: 'interface' },
  ...tuningTabs.map((tab): Route => ({ name: 'tuning', tab })),
  { name: 'trends' },
  { name: 'queue' },
  { name: 'cost' },
  { name: 'delivery' },
]

describe('help content', () => {
  it('explains every page with at least one panel', () => {
    for (const [name, help] of Object.entries(PAGE_HELP)) {
      expect(help.title, name).not.toBe('')
      expect(help.panels.length, name).toBeGreaterThan(0)
    }
  })

  it('says a word that only a specialist knows after the plain one, in brackets', () => {
    const said = Object.entries(PAGE_HELP).flatMap(([page, help]) =>
      [help.summary, help.reading ?? '', ...help.panels.map((p) => p.text)].map((text) => ({ page, text })),
    )
    expect(said.filter(({ text }) => SPECIALIST.test(text.replace(/\([^)]*\)/g, '')))).toEqual([])
  })

  it('speaks of every repository on a page that shows them all, and of one on a page of its own', () => {
    const one = /\b(one|this|a|the) repository\b/i
    const pages = FLEET.map(helpKeyOf)
    expect(pages.filter((page) => page.startsWith('repo-'))).toEqual([])
    expect(pages.filter((page) => one.test(PAGE_HELP[page].summary))).toEqual([])
    const tabs = repoTabs.map((tab) => helpKeyOf({ name: 'repo', repo: 'o/r', tab }))
    expect(tabs.filter((tab) => !one.test(PAGE_HELP[tab].summary))).toEqual([])
  })

  it('offers a tour only on Home and the run page', () => {
    const toured = Object.entries(PAGE_HELP)
      .filter(([, h]) => h.tour !== undefined)
      .map(([name]) => name)
    expect(toured.toSorted()).toEqual(['overview', 'run'])
  })

  it('finds a word of the glossary by its plain name and by the one a specialist looks for', () => {
    for (const want of [
      'uneven split',
      'shard imbalance',
      'longest path',
      'critical path',
      'usual time',
      'median',
      'slowest 5%',
      'p95',
      'saturation',
      'waiting time',
      'only reports other jobs',
      'sink',
      'flaky',
    ])
      expect(named(want).length, want).toBe(1)
  })

  it('explains a word in plain words, and a specialist word only under its own name', () => {
    expect(GLOSSARY.filter((t) => SPECIALIST.test(plain(t))).map((t) => t.term)).toEqual([])
    expect(GLOSSARY.filter((t) => t.also && SPECIALIST.test(t.term)).map((t) => t.term)).toEqual([])
  })

  it('keeps the glossary sorted and free of duplicates', () => {
    const names = GLOSSARY.map((t) => t.term)
    expect(new Set(names).size).toBe(names.length)
    expect(names).toEqual(names.toSorted((a, b) => a.localeCompare(b)))
  })

  it('explains every tab of a repository, of Performance, of Alerting and of Settings under an entry of its own', () => {
    const keys = [
      ...repoTabs.map((tab) => helpKeyOf({ name: 'repo', repo: 'o/r', tab })),
      ...tuningTabs.map((tab) => helpKeyOf({ name: 'tuning', tab })),
      ...alertingTabs.map((tab) => helpKeyOf({ name: 'alerting', tab })),
      ...settingsTabs.map((tab) => helpKeyOf({ name: 'settings', tab })),
    ]
    expect(new Set(keys).size).toBe(keys.length)
    for (const key of keys) expect(PAGE_HELP[key].title, key).not.toBe('')
  })

  it('explains the tab that a page opens with when the address names none', () => {
    expect(helpKeyOf({ name: 'alerting' })).toBe('alerting-rules')
    expect(helpKeyOf({ name: 'settings' })).toBe('settings-general')
    expect(helpKeyOf({ name: 'rules' })).toBe('alerting-rules')
  })

  it('calls a section of Settings by the name of its tab', () => {
    for (const { value, label } of settingsTabInfos)
      expect(PAGE_HELP[helpKeyOf({ name: 'settings', tab: value })].title).toBe(label)
  })

  it('does not explain Home at an address that has no page', () => {
    expect(PAGE_HELP[helpKeyOf({ name: 'notfound', path: '/nowhere' })].title).toBe('No such page')
  })
})
