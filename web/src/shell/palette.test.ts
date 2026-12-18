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
  togglePin: noop,
  toggleSidebar: noop,
  copyAnalysis: noop,
  showHelp: noop,
  refresh: noop,
  setRange: noop,
}

const ctx = (over: Partial<PaletteContext> = {}): PaletteContext => ({
  repos: ['o/a', 'o/b'],
  repo: 'o/a',
  isAdmin: false,
  dark: false,
  pinned: false,
  hasAnalysis: false,
  collapsible: true,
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
const pinLabel = (c: PaletteContext) => buildItems(c, handlers).find((i) => i.id === 'act:pin')?.label

describe('buildItems', () => {
  it('lists pages for everyone and the admin pages only for admins', () => {
    expect(ids(ctx())).not.toContain('page:audit')
    expect(ids(ctx({ isAdmin: true }))).toContain('page:audit')
  })
  it('offers copy analysis only when a run is open', () => {
    expect(buildItems(ctx(), handlers).some((i) => i.id === 'act:copy')).toBe(false)
    expect(buildItems(ctx({ hasAnalysis: true }), handlers).some((i) => i.id === 'act:copy')).toBe(true)
  })
  it('names the pin action after the current repository', () => {
    expect(pinLabel(ctx())).toBe('Pin o/a')
    expect(pinLabel(ctx({ pinned: true }))).toBe('Unpin o/a')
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
