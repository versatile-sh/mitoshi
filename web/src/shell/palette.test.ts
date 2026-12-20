import { describe, expect, it } from 'vite-plus/test'
import {
  buildItems,
  numericTarget,
  rank,
  searchItems,
  type PaletteContext,
  type PaletteHandlers,
} from './palette'
import type { RunSummary } from '../model/types'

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
  runs: [],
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
    expect(rank('run', 'Runs')).toBe(0)
    expect(rank('uns', 'Runs') ?? 99).toBeGreaterThan(0)
    expect(rank('zzz', 'Runs')).toBeNull()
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
  it('jumps to the pull request for a short number with no matching run', () => {
    const c = ctx()
    const found = searchItems(buildItems(c, handlers), '712', c, handlers)
    expect(found.map((i) => i.id).slice(0, 2)).toEqual(['jump:pr:712'])
  })
  it('jumps to the run id for a long number', () => {
    const c = ctx()
    const found = searchItems(buildItems(c, handlers), '#50659250871', c, handlers)
    expect(found[0]?.id).toBe('jump:run:50659250871')
    expect(found[0]?.label).toBe('Run id 50659250871')
    expect(found.some((i) => i.id.startsWith('jump:pr:'))).toBe(false)
  })
  it('offers no jump target without a repository', () => {
    const c = ctx({ repo: '' })
    expect(searchItems(buildItems(c, handlers), '712', c, handlers)).toEqual([])
  })
})

const run = (over: Partial<RunSummary> & { id: number }): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T15:06:04Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

const recent = [
  run({ id: 1, number: 690, title: 'bump deps', branch: 'main', actor: 'dev' }),
  run({ id: 2, number: 69, title: 'fix flaky cache', branch: 'fix/cache', actor: 'maria' }),
  run({ id: 3, number: 70, workflow: 'release', title: 'cut v2', branch: 'main', actor: 'dev' }),
  run({ id: 4, number: 69, repo: 'o/b', title: 'other repo', actor: 'zed' }),
]

describe('runs in the palette', () => {
  const c = ctx({ runs: recent })
  const find = (q: string) => searchItems(buildItems(c, handlers), q, c, handlers)
  it('ranks the run named like "ci #69" first', () => {
    const first = find('ci #69').find((i) => i.group === 'Runs')
    expect(first?.id).toBe('run:o/a:2:1')
    expect(first?.label).toBe('ci #69')
  })
  it('finds a run by workflow and repository, title, branch and actor', () => {
    expect(find('release').map((i) => i.id)).toContain('run:o/a:3:1')
    expect(find('flaky').map((i) => i.id)).toContain('run:o/a:2:1')
    expect(find('fix/cache').map((i) => i.id)).toContain('run:o/a:2:1')
    expect(find('maria').map((i) => i.id)).toContain('run:o/a:2:1')
    expect(find('ci o/b').map((i) => i.id)).toContain('run:o/b:4:1')
  })
  it('puts the run number match before the pull request for #N', () => {
    const found = find('#69')
    expect(found.slice(0, 3).map((i) => i.id)).toEqual([
      'jump:run:o/a:2:1',
      'jump:run:o/b:4:1',
      'jump:pr:69',
    ])
    expect(found[0]?.label).toBe('Run #69 · ci')
    expect(found.filter((i) => i.id === 'run:o/a:2:1')).toEqual([])
  })
  it('opens the run on select', () => {
    const hashes: string[] = []
    const found = searchItems(buildItems(c, handlers), 'flaky', c, { ...handlers, go: (h) => hashes.push(h) })
    found.find((i) => i.id === 'run:o/a:2:1')?.onSelect()
    expect(hashes).toEqual(['#/run/o/a/2/1'])
  })
  it('lists no run for an empty query or a repositories-only palette', () => {
    expect(find('').some((i) => i.group === 'Runs')).toBe(false)
    const only = ctx({ runs: recent, reposOnly: true })
    expect(searchItems(buildItems(only, handlers), 'ci', only, handlers).some((i) => i.group === 'Runs')).toBe(
      false,
    )
  })
})

const open = (q: string) => {
  const hashes: string[] = []
  const c = ctx()
  const found = searchItems(buildItems(c, handlers), q, c, { ...handlers, go: (h) => hashes.push(h) })
  found[0]?.onSelect()
  return { found, hashes }
}

describe('pasted GitHub links', () => {
  it('offers one Open in Mitoshi item that goes to the run', () => {
    const { found, hashes } = open('https://github.com/versatile-sh/mitoshi/actions/runs/50659250871')
    expect(found.map((i) => i.label)).toEqual(['Open in Mitoshi'])
    expect(hashes).toEqual(['#/run/versatile-sh/mitoshi/50659250871/0'])
  })
  it('offers nothing for text that is not a GitHub link', () => {
    expect(open('https://example.com/o/r/pull/1').hashes).toEqual([])
  })
})
