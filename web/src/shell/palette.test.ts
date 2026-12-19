import { describe, expect, it } from 'vite-plus/test'
import {
  buildItems,
  numericTarget,
  rank,
  searchItems,
  type PaletteContext,
  type PaletteHandlers,
} from './palette'

const noop = () => {}
const handlers: PaletteHandlers = {
  go: noop,
  toggleTheme: noop,
  toggleFavourite: noop,
  switchOrg: noop,
  toggleSidebar: noop,
  copyAnalysis: noop,
  showHelp: noop,
  askAssistant: noop,
  refresh: noop,
  setRange: noop,
}

const ctx = (over: Partial<PaletteContext> = {}): PaletteContext => ({
  repos: ['o/a', 'o/b'],
  favourites: [],
  reposOnly: false,
  repo: 'o/a',
  orgs: ['o', 'p'],
  org: 'o',
  isAdmin: false,
  dark: false,
  favourite: false,
  hasAnalysis: false,
  collapsible: true,
  ai: false,
  ...over,
})

describe('rank', () => {
  it('prefers a prefix match over a later match and drops a miss', () => {
    expect(rank('pip', 'Pipelines')).toBe(0)
    expect(rank('lines', 'Pipelines') ?? 99).toBeGreaterThan(0)
    expect(rank('zzz', 'Pipelines')).toBeNull()
  })
  it('matches the detail when the label does not', () => {
    expect(rank('findings', 'Insights', 'Findings of every detector')).not.toBeNull()
  })
  it('requires every token', () => {
    expect(rank('pull zzz', 'Pull requests')).toBeNull()
    expect(rank('', 'anything')).toBe(0)
  })
})

describe('numericTarget', () => {
  it('reads a bare or hash-prefixed number', () => {
    expect(numericTarget('12')).toBe(12)
    expect(numericTarget(' #704 ')).toBe(704)
    expect(numericTarget('12a')).toBeNull()
    expect(numericTarget('0')).toBeNull()
  })
})

const ids = (c: PaletteContext) => buildItems(c, handlers).map((i) => i.id)
const favouriteLabel = (c: PaletteContext) =>
  buildItems(c, handlers).find((i) => i.id === 'act:favourite')?.label

describe('buildItems', () => {
  it('lists pages for everyone and the admin pages only for admins', () => {
    expect(ids(ctx())).not.toContain('page:audit')
    expect(ids(ctx({ isAdmin: true }))).toContain('page:audit')
  })
  it('opens Integrations and the administration pages as tabs of Settings', () => {
    const hashes: string[] = []
    const go = (hash: string) => hashes.push(hash)
    const items = buildItems(ctx({ isAdmin: true }), { ...handlers, go })
    for (const id of ['page:integrations', 'page:access', 'page:audit', 'page:policy', 'page:compliance'])
      items.find((i) => i.id === id)?.onSelect()
    expect(hashes).toEqual([
      '#/settings/integrations',
      '#/settings/access',
      '#/settings/audit',
      '#/settings/policy',
      '#/settings/compliance',
    ])
    expect(ids(ctx())).toContain('page:integrations')
  })
  it('offers copy analysis only when a run is open', () => {
    expect(buildItems(ctx(), handlers).some((i) => i.id === 'act:copy')).toBe(false)
    expect(buildItems(ctx({ hasAnalysis: true }), handlers).some((i) => i.id === 'act:copy')).toBe(true)
  })
  it('names the favourite action after the current repository', () => {
    expect(favouriteLabel(ctx())).toBe('Add o/a to favourites')
    expect(favouriteLabel(ctx({ favourite: true }))).toBe('Remove o/a from favourites')
  })
  it('switches to every other organization', () => {
    const found = buildItems(ctx({ orgs: ['o', 'p', 'local'] }), handlers)
    expect(found.filter((i) => i.id.startsWith('org:')).map((i) => i.label)).toEqual([
      'Switch to p',
      'Switch to Local',
    ])
  })
  it('offers Ask Mitoshi only while the assistant is on', () => {
    expect(ids(ctx())).not.toContain('act:ask')
    expect(ids(ctx({ ai: true }))).toContain('act:ask')
  })
  it('does not offer to switch to the organization already open', () => {
    expect(ids(ctx({ orgs: ['O', 'p'], org: 'o' }))).not.toContain('org:O')
  })
})

describe('repositories', () => {
  const c = ctx({ repos: ['o/a', 'o/b', 'o/c'], favourites: ['O/C'] })
  it('lead with the favourites, in their own group', () => {
    const found = searchItems(buildItems(c, handlers), 'o/', c, handlers).filter((i) =>
      i.id.startsWith('repo:'),
    )
    expect(found.map((i) => [i.label, i.group])).toEqual([
      ['o/c', 'Favourites'],
      ['o/a', 'Repositories'],
      ['o/b', 'Repositories'],
    ])
  })
  it('are alone when the palette is scoped to them', () => {
    const only = ctx({ ...c, reposOnly: true })
    const found = searchItems(buildItems(only, handlers), '', only, handlers)
    expect(found.map((i) => i.id)).toEqual(['repo:o/c', 'repo:o/a', 'repo:o/b'])
  })
})

describe('searchItems', () => {
  it('filters by the query and ranks the closest first', () => {
    const c = ctx()
    const found = searchItems(buildItems(c, handlers), 'pull', c, handlers)
    expect(found[0]?.label.toLowerCase()).toContain('pull')
    expect(
      found.every(
        (i) => i.label.toLowerCase().includes('pull') || (i.detail ?? '').toLowerCase().includes('pull'),
      ),
    ).toBe(true)
  })
  it('puts jump targets first for a number', () => {
    const c = ctx()
    const found = searchItems(buildItems(c, handlers), '712', c, handlers)
    expect(found.map((i) => i.id).slice(0, 2)).toEqual(['jump:run:712', 'jump:pr:712'])
  })
  it('offers no jump target without a repository', () => {
    const c = ctx({ repo: '' })
    expect(searchItems(buildItems(c, handlers), '712', c, handlers)).toEqual([])
  })
})
