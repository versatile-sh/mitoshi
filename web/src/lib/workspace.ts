import { ownerOf } from './repo'

export type Category = { id: string; org: string; name: string; icon: string; repos: string[] }

export type Preferences = {
  org: string
  favourites: string[]
  categories: Category[]
  updated_at?: string
}

export type CategoryDraft = { id: string; org: string; name: string; icon: string; repos: string[] }

export type Lens = { kind: 'all' } | { kind: 'favourites' } | { kind: 'category'; id: string }

export const LOCAL_ORG = 'local'
export const ALL_LENS: Lens = { kind: 'all' }
export const NAME_MAX = 40
export const CATEGORIES_PER_ORG = 24
export const DEFAULT_ICON = 'folder'

export const emptyPreferences = (): Preferences => ({ org: '', favourites: [], categories: [] })

const lower = (s: string): string => s.toLowerCase()

export const sameOrg = (a: string, b: string): boolean => lower(a) === lower(b)

export const sameRepo = (a: string, b: string): boolean => lower(a) === lower(b)

const hasRepo = (list: string[], repo: string): boolean => list.some((r) => sameRepo(r, repo))

const without = (list: string[], repo: string): string[] => list.filter((r) => !sameRepo(r, repo))

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const REPO_REF = /^[A-Za-z0-9_.-]{1,100}\/[A-Za-z0-9_.-]{1,100}$/

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string' && REPO_REF.test(x)) : []

const readCategory = (v: unknown): Category | null => {
  if (!isRecord(v)) return null
  const { id, org, name, icon } = v
  if (typeof id !== 'string' || typeof org !== 'string' || typeof name !== 'string') return null
  return { id, org, name, icon: typeof icon === 'string' ? icon : DEFAULT_ICON, repos: strings(v['repos']) }
}

/** The preferences a stored or received value stands for; anything that is not a document gives null, and a bad part is dropped. */
export const readPreferences = (v: unknown): Preferences | null => {
  if (!isRecord(v)) return null
  const categories = Array.isArray(v['categories'])
    ? v['categories'].flatMap((c) => {
        const read = readCategory(c)
        return read === null ? [] : [read]
      })
    : []
  const at = v['updated_at']
  return {
    org: typeof v['org'] === 'string' ? v['org'] : '',
    favourites: strings(v['favourites']),
    categories,
    ...(typeof at === 'string' ? { updated_at: at } : {}),
  }
}

/** What the server accepts: the document without the fields it sets itself. */
export const bodyOf = ({ org, favourites, categories }: Preferences): Omit<Preferences, 'updated_at'> => ({
  org,
  favourites,
  categories,
})

export const isEmpty = (p: Preferences): boolean =>
  p.org === '' && p.favourites.length === 0 && p.categories.length === 0

export const toggleFavourite = (p: Preferences, repo: string): Preferences => ({
  ...p,
  favourites: hasRepo(p.favourites, repo) ? without(p.favourites, repo) : [...p.favourites, repo],
})

export const isFavourite = (p: Preferences, repo: string): boolean => hasRepo(p.favourites, repo)

export const categoriesOf = (p: Preferences, org: string): Category[] =>
  p.categories.filter((c) => sameOrg(c.org, org))

export const categoryById = (p: Preferences, id: string): Category | undefined =>
  p.categories.find((c) => c.id === id)

export const cleanName = (name: string): string => name.trim().replace(/\s+/g, ' ')

/** Why a category cannot be saved as drafted, or null when it can. */
export const categoryIssue = (p: Preferences, d: CategoryDraft): string | null => {
  const name = cleanName(d.name)
  if (name === '') return 'Give the category a name.'
  if (Array.from(name).length > NAME_MAX) return `Use at most ${NAME_MAX} characters.`
  const others = categoriesOf(p, d.org).filter((c) => c.id !== d.id)
  if (others.some((c) => lower(c.name) === lower(name))) return 'Another category here has this name.'
  if (!p.categories.some((c) => c.id === d.id) && others.length >= CATEGORIES_PER_ORG)
    return `An organization holds at most ${CATEGORIES_PER_ORG} categories.`
  return null
}

export const upsertCategory = (p: Preferences, d: CategoryDraft): Preferences => {
  const next: Category = {
    id: d.id,
    org: d.org,
    name: cleanName(d.name),
    icon: d.icon,
    repos: d.repos.filter(
      (r, i) =>
        ownerOf(r) !== '' && sameOrg(ownerOf(r), d.org) && d.repos.findIndex((x) => sameRepo(x, r)) === i,
    ),
  }
  const exists = p.categories.some((c) => c.id === d.id)
  return {
    ...p,
    categories: exists ? p.categories.map((c) => (c.id === d.id ? next : c)) : [...p.categories, next],
  }
}

export const removeCategory = (p: Preferences, id: string): Preferences => ({
  ...p,
  categories: p.categories.filter((c) => c.id !== id),
})

export const lensKey = (l: Lens): string => (l.kind === 'category' ? `category:${l.id}` : l.kind)

export const readLens = (raw: string | null): Lens => {
  if (raw === 'favourites') return { kind: 'favourites' }
  if (raw?.startsWith('category:') && raw.length > 'category:'.length)
    return { kind: 'category', id: raw.slice('category:'.length) }
  return ALL_LENS
}

/** A lens that points at a category the person no longer has, or in another organization, is the whole organization. */
export const settleLens = (l: Lens, p: Preferences, org: string): Lens => {
  if (l.kind !== 'category') return l
  const found = categoryById(p, l.id)
  return found !== undefined && sameOrg(found.org, org) ? l : ALL_LENS
}

export const favouritesFirst = (repos: string[], p: Preferences): string[] => [
  ...repos.filter((r) => isFavourite(p, r)),
  ...repos.filter((r) => !isFavourite(p, r)),
]

export const inOrg = (repos: string[], org: string): string[] => repos.filter((r) => sameOrg(ownerOf(r), org))

/** The repositories of an organization a lens lets through, favourites first. */
export const lensRepos = (repos: string[], l: Lens, p: Preferences, org: string): string[] => {
  const mine = inOrg(repos, org)
  if (l.kind === 'all') return favouritesFirst(mine, p)
  if (l.kind === 'favourites') return mine.filter((r) => isFavourite(p, r))
  const found = categoryById(p, l.id)
  if (found === undefined) return favouritesFirst(mine, p)
  return favouritesFirst(
    mine.filter((r) => hasRepo(found.repos, r)),
    p,
  )
}

export const categoryNamesOf = (p: Preferences, repo: string, org: string): string[] =>
  categoriesOf(p, org)
    .filter((c) => hasRepo(c.repos, repo))
    .map((c) => c.name)

/** The organizations of a list of repositories, the first spelling of each, `local` last. */
export const orgsOf = (repos: string[]): string[] => {
  const seen = new Map<string, string>()
  for (const r of repos) {
    const owner = ownerOf(r)
    if (owner !== '' && !seen.has(lower(owner))) seen.set(lower(owner), owner)
  }
  return [...seen.values()].toSorted(
    (a, b) => Number(sameOrg(a, LOCAL_ORG)) - Number(sameOrg(b, LOCAL_ORG)) || a.localeCompare(b),
  )
}

/** The organization the screen is in: the open repository's, else the one the person chose, else the first, always spelled as the list spells it. */
export const resolveOrg = (orgs: string[], routeRepo: string, saved: string): string => {
  if (routeRepo !== '') {
    const owner = ownerOf(routeRepo)
    return orgs.find((o) => sameOrg(o, owner)) ?? owner
  }
  return orgs.find((o) => sameOrg(o, saved)) ?? orgs[0] ?? ''
}

export const orgLabel = (org: string): string => (sameOrg(org, LOCAL_ORG) ? 'Local' : org)

/** The first repository to remember in an organization, so a shortcut that needs one has one. */
export const firstRepoOf = (repos: string[], org: string): string => inOrg(repos, org).toSorted()[0] ?? ''
