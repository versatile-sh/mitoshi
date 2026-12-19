import { describe, expect, it } from 'vite-plus/test'
import {
  ALL_LENS,
  CATEGORIES_PER_ORG,
  categoryIssue,
  emptyPreferences,
  favouritesFirst,
  firstRepoOf,
  inOrg,
  lensKey,
  lensRepos,
  orgsOf,
  readLens,
  readPreferences,
  removeCategory,
  resolveOrg,
  settleLens,
  toggleFavourite,
  upsertCategory,
  type Category,
  type Preferences,
} from './workspace'

const repos = ['acme/web', 'acme/api', 'acme/docs', 'zed/lib', 'local/scratch']

const web: Category = { id: 'c1', org: 'acme', name: 'Web', icon: 'globe', repos: ['acme/web', 'acme/docs'] }

const prefs = (over: Partial<Preferences> = {}): Preferences => ({
  ...emptyPreferences(),
  org: 'acme',
  categories: [web],
  ...over,
})

describe('organizations', () => {
  it('lists each owner once, with local last', () => {
    expect(orgsOf(repos)).toEqual(['acme', 'zed', 'local'])
    expect(orgsOf(['A/x', 'a/y'])).toEqual(['A'])
  })

  it('opens the organization of the open repository before the saved one', () => {
    const orgs = orgsOf(repos)
    expect(resolveOrg(orgs, 'zed/lib', 'acme')).toBe('zed')
    expect(resolveOrg(orgs, 'ZED/lib', 'acme')).toBe('zed')
    expect(resolveOrg(orgs, 'gone/lib', 'acme')).toBe('gone')
    expect(resolveOrg(orgs, '', 'ZED')).toBe('zed')
    expect(resolveOrg(orgs, '', 'gone')).toBe('acme')
    expect(resolveOrg([], '', 'acme')).toBe('')
  })

  it('keeps only the repositories of one organization, whatever the case', () => {
    expect(inOrg(repos, 'ACME')).toEqual(['acme/web', 'acme/api', 'acme/docs'])
    expect(firstRepoOf(repos, 'acme')).toBe('acme/api')
    expect(firstRepoOf(repos, 'nobody')).toBe('')
  })
})

describe('favourites', () => {
  it('toggle on and off, ignoring the case of the name', () => {
    const on = toggleFavourite(emptyPreferences(), 'acme/web')
    expect(on.favourites).toEqual(['acme/web'])
    expect(toggleFavourite(on, 'ACME/Web').favourites).toEqual([])
  })

  it('go first without reordering the rest', () => {
    const p = prefs({ favourites: ['acme/docs'] })
    expect(favouritesFirst(['acme/web', 'acme/api', 'acme/docs'], p)).toEqual([
      'acme/docs',
      'acme/web',
      'acme/api',
    ])
  })
})

describe('lenses', () => {
  const p = prefs({ favourites: ['acme/docs', 'zed/lib'] })

  it('let the whole organization through, favourites first', () => {
    expect(lensRepos(repos, ALL_LENS, p, 'acme')).toEqual(['acme/docs', 'acme/web', 'acme/api'])
  })

  it('narrow to the favourites of the organization only', () => {
    expect(lensRepos(repos, { kind: 'favourites' }, p, 'acme')).toEqual(['acme/docs'])
  })

  it('narrow to a category, favourites first', () => {
    expect(lensRepos(repos, { kind: 'category', id: 'c1' }, p, 'acme')).toEqual(['acme/docs', 'acme/web'])
  })

  it('fall back to the organization when the category is gone', () => {
    expect(lensRepos(repos, { kind: 'category', id: 'nope' }, p, 'acme')).toHaveLength(3)
    expect(settleLens({ kind: 'category', id: 'nope' }, p, 'acme')).toEqual(ALL_LENS)
    expect(settleLens({ kind: 'category', id: 'c1' }, p, 'zed')).toEqual(ALL_LENS)
    expect(settleLens({ kind: 'category', id: 'c1' }, p, 'acme')).toEqual({ kind: 'category', id: 'c1' })
  })

  it('survive a round trip through storage', () => {
    for (const l of [ALL_LENS, { kind: 'favourites' } as const, { kind: 'category', id: 'c1' } as const])
      expect(readLens(lensKey(l))).toEqual(l)
    expect(readLens('category:')).toEqual(ALL_LENS)
    expect(readLens(null)).toEqual(ALL_LENS)
  })
})

describe('categories', () => {
  const draft = {
    id: 'c2',
    org: 'acme',
    name: '  Core   platform ',
    icon: 'cpu',
    repos: ['acme/api', 'ACME/api', 'zed/lib'],
  }

  it('are named, within a size, uniquely inside their organization', () => {
    expect(categoryIssue(prefs(), { ...draft, name: '   ' })).not.toBeNull()
    expect(categoryIssue(prefs(), { ...draft, name: 'x'.repeat(41) })).not.toBeNull()
    expect(categoryIssue(prefs(), { ...draft, name: 'web' })).not.toBeNull()
    expect(categoryIssue(prefs(), { ...draft, id: 'c1', name: 'WEB' })).toBeNull()
    expect(categoryIssue(prefs(), { ...draft, org: 'zed', name: 'Web' })).toBeNull()
  })

  it('stop at the limit of one organization', () => {
    const many = prefs({
      categories: Array.from({ length: CATEGORIES_PER_ORG }, (_, i) => ({
        ...web,
        id: `k${i}`,
        name: `n${i}`,
      })),
    })
    expect(categoryIssue(many, draft)).not.toBeNull()
    expect(categoryIssue(many, { ...draft, id: 'k0', name: 'renamed' })).toBeNull()
  })

  it('are saved clean: trimmed name, only repositories of their organization, each once', () => {
    const saved = upsertCategory(prefs(), draft).categories.find((c) => c.id === 'c2')
    expect(saved).toEqual({ id: 'c2', org: 'acme', name: 'Core platform', icon: 'cpu', repos: ['acme/api'] })
  })

  it('are replaced in place when saved again, and removed by id', () => {
    const renamed = upsertCategory(prefs(), { ...web, name: 'Frontend' })
    expect(renamed.categories).toHaveLength(1)
    expect(renamed.categories[0]?.name).toBe('Frontend')
    expect(removeCategory(renamed, 'c1').categories).toEqual([])
  })
})

describe('reading a stored document', () => {
  it('refuses what is not a document', () => {
    expect(readPreferences(null)).toBeNull()
    expect(readPreferences('x')).toBeNull()
  })

  it('keeps what is sound and drops the rest', () => {
    const read = readPreferences({
      org: 'acme',
      favourites: ['acme/web', 3],
      categories: [web, { id: 1 }, null],
      updated_at: '2026-12-18T10:00:00Z',
    })
    expect(read).toEqual({
      org: 'acme',
      favourites: ['acme/web'],
      categories: [web],
      updated_at: '2026-12-18T10:00:00Z',
    })
  })

  it('drops a favourite that is not an owner and a name', () => {
    expect(readPreferences({ favourites: ['acme/web', 'web', 'a/b/c', ' x/y'] })?.favourites).toEqual([
      'acme/web',
    ])
  })

  it('gives a category without an icon the folder', () => {
    expect(readPreferences({ categories: [{ id: 'a', org: 'o', name: 'n' }] })?.categories[0]?.icon).toBe(
      'folder',
    )
  })
})
