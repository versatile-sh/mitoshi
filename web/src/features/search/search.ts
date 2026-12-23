import { parseRoute, repoOf } from '../../app/route'
import { fold, readQuery, scoreOf, type Query } from '../../lib/match'
import { shortRepo } from '../../lib/repo'
import { navPageOf } from '../../shell/nav'
import type { PaletteItem } from '../../ui'
import type { SettingsDoc } from '../settings/model'
import type { SettingsReader } from '../settings/tabs'
import { entryOf, FAVOURITE, HERE, ofOneKind, type Entry, type Kind } from './entry'
import { explained, rank } from './find'
import { guessOf, isRunId, linkEntry, numberIn } from './jumps'
import type { Known } from './known'
import {
  furtherItems,
  pageEntries,
  pageTabEntries,
  repoTabEntries,
  screenTabEntries,
  settingEntriesOf,
} from './places'
import { rootOf, type Place } from './recent'
import { fileEntries, jobEntries, prEntry, repoEntry, runEntry, workflowEntries } from './things'

/** Everything one opening of the search is made from; `only` is the repository the page on screen shows alone. */
export type Source = {
  known: Known
  repos: readonly string[]
  favourites: readonly string[]
  org: string
  here: string
  only: string | null
  lastRepo: string
  who: SettingsReader
  settings: SettingsDoc | null | undefined
  places: readonly Place[]
  onlyRepos: boolean
  screenActs: readonly Entry[]
  otherActs: readonly Entry[]
}

/** The most rows a search lists: more than fit, few enough to be drawn again at every letter. */
export const MOST = 40

const RECENT = 100
const NAMED = 2
const REPOS_WITH_TABS = 4
const START = { recent: 5, running: 3, acts: 6, favourites: 5 } as const

type Index = {
  entries: ReadonlyMap<string, Entry>
  repos: readonly Entry[]
  recent: readonly Entry[]
}

const keyed = (entries: Iterable<Entry>): Map<string, Entry> => {
  const all = new Map<string, Entry>()
  for (const entry of entries) if (!all.has(entry.item.id)) all.set(entry.item.id, entry)
  return all
}

/** A place that is no longer in the cache, under the name it had when it was left. */
const byOldName = (place: Place, id: string, kind: Kind, icon: PaletteItem['icon']): Entry | null =>
  place.label === undefined
    ? null
    : entryOf({ id, label: place.label, detail: place.detail, own: place.own, icon, kind, to: place.to })

const recentOf = (source: Source, entries: ReadonlyMap<string, Entry>): Entry[] => {
  const at = new Map<string, Entry>()
  for (const entry of entries.values())
    if (entry.item.to !== undefined && !at.has(entry.item.to)) at.set(entry.item.to, entry)
  const mine = new Set(source.repos)
  const here = rootOf(source.here)
  const entryFor = (place: Place): Entry | null => {
    const route = parseRoute(place.to)
    const repo = repoOf(route)
    if (place.to === here || (repo !== null && !mine.has(repo))) return null
    if (route.name === 'run') {
      const id = `run:${route.repo}#${route.id}`
      return entries.get(id) ?? byOldName(place, id, 'Run', 'workflow')
    }
    if (route.name === 'pr') {
      const id = `pr:${route.repo}#${route.number}`
      return entries.get(id) ?? byOldName(place, id, 'Pull request', 'pr')
    }
    const listed = at.get(place.to)
    const page = navPageOf(route)
    if (listed || !page || repo === null) return listed ?? null
    const { label, icon } = page
    const detail = shortRepo(repo, source.org)
    return entryOf({ id: `place:${place.to}`, label, detail, icon, kind: 'Page', to: place.to })
  }
  return source.places.flatMap((place, i) => {
    const entry = entryFor(place)
    return entry ? [{ ...entry, near: entry.near + RECENT - i }] : []
  })
}

const reposOf = (source: Source): Entry[] => {
  const {
    repos,
    org,
    favourites,
    only,
    known: { health },
  } = source
  const starred = new Set(favourites)
  return repos.map((name) =>
    repoEntry(name, org, health.get(name), starred.has(name) ? FAVOURITE : name === only ? HERE : 0),
  )
}

const unkind = <T extends { kind?: string | undefined }>(item: T): T => ({ ...item, kind: undefined })

const indexOf = (source: Source): Index => {
  const repos = reposOf(source)
  if (source.onlyRepos) {
    const alike = repos.map(ofOneKind)
    return { entries: keyed(alike), repos: alike, recent: [] }
  }
  const { known: read, org, here, only, favourites } = source
  const near = (name: string): number => (name === only ? HERE : 0)
  const route = parseRoute(here)
  const view =
    route.name === 'run'
      ? read.views.find((v) => v.run.id === route.id && v.run.repo === route.repo)
      : undefined
  const tabbed = new Set([only ?? source.lastRepo, ...favourites].filter(Boolean))
  const entries = keyed([
    ...pageEntries(),
    ...repos,
    ...source.screenActs,
    ...source.otherActs,
    ...screenTabEntries(route, view),
    ...pageTabEntries(),
    ...[...tabbed].flatMap((name) => repoTabEntries(name, org)),
    ...workflowEntries(read.runs, org, near),
    ...read.prs.map((pr) => prEntry(pr, org, near(pr.repo))),
    ...read.runs.map((run) => runEntry(run, org, near(run.repo))),
    ...settingEntriesOf(source.who, source.settings),
    ...read.views.flatMap((v) => jobEntries(v, org, v === view ? HERE : 0)),
    ...(route.name === 'pr' ? fileEntries(route, read.files.get(`${route.repo}#${route.number}`)) : []),
  ])
  const recent = recentOf(source, entries)
  for (const entry of recent) entries.set(entry.item.id, entry)
  return { entries, repos, recent }
}

const RECENT_GROUP = 'Recent'

/** The groups one after the other, each thing once, where it comes first. Only a group of many kinds says what each of its rows is. */
const inGroups = (groups: readonly (readonly [string, readonly Entry[]])[]): PaletteItem[] => {
  const seen = new Set<string>()
  return groups
    .flatMap(([group, entries]) =>
      entries.flatMap(({ item }) => {
        if (seen.has(item.id)) return []
        seen.add(item.id)
        return [{ ...(group === RECENT_GROUP ? item : unkind(item)), group }]
      }),
    )
    .slice(0, MOST)
}

const startOf = (source: Source, { entries, repos, recent }: Index): PaletteItem[] => {
  const starred = new Set(source.favourites.map((name) => `repo:${name}`))
  const favourites = repos.filter((r) => starred.has(r.item.id))
  if (source.onlyRepos)
    return inGroups([
      ['Favourites', favourites],
      ['Repositories', repos],
    ])
  const running = source.known.runs
    .filter((run) => run.status !== 'completed')
    .slice(0, START.running)
    .flatMap((run) => entries.get(`run:${run.repo}#${run.id}`) ?? [])
  return inGroups([
    [RECENT_GROUP, recent.slice(0, START.recent)],
    ['Running now', running],
    ['On this page', source.screenActs.filter((a) => !a.item.disabled).slice(0, START.acts)],
    ['Favourites', favourites.slice(0, START.favourites)],
    ['Pages', pageEntries()],
  ])
}

const nameOfRepo = (entry: Entry): string => entry.item.id.slice('repo:'.length)

const isNamedBy = (word: string, { text }: Entry): boolean =>
  (scoreOf({ whole: word, words: [word] }, text) ?? NAMED) < NAMED

const repoNamedBy = (repos: readonly Entry[], words: readonly string[]): string | null => {
  const [best] = rank(repos, { whole: words.join('/'), words }, 1, true)
  return best ? nameOfRepo(best) : null
}

/** What a number may name in the repository that the other words name, or in the one on screen. Where neither says one, `orElse` is asked. */
const guessesIn = (
  source: Source,
  { entries, repos }: Index,
  { words }: Query,
  orElse: () => string,
): Entry[] => {
  const numbers = words.flatMap((word) => numberIn(word) ?? [])
  const [n] = numbers
  if (n === undefined || numbers.length > 1) return []
  const run = isRunId(n) ? source.known.runs.find((r) => r.id === n) : undefined
  if (run) {
    const entry = runEntry(run, source.org, HERE)
    const names = [String(n)]
    return [{ ...entry, text: { ...entry.text, names }, unseen: { ...entry.unseen, names } }]
  }
  const others = words.filter((word) => numberIn(word) === null)
  const repo = others.length > 0 ? repoNamedBy(repos, others) : (source.only ?? orElse())
  if (!repo) return []
  const guess = guessOf(n, repo, source.org)
  return entries.has(guess.item.id) ? [] : [guess]
}

/** The repositories that one of several words names, such as vtc for `vtc logs`: their tabs are searched as well. */
const reposWithTabs = ({ repos }: Index, { words }: Query): string[] =>
  words.length < 2
    ? []
    : repos
        .filter((repo) => words.some((word) => isNamedBy(word, repo)))
        .slice(0, REPOS_WITH_TABS)
        .map(nameOfRepo)

/** What was typed without the owner that every name here leaves out, so that `owner/name#12` finds what `name#12` finds. */
const withoutOwner = (text: string, org: string): string => {
  const typed = fold(text)
  const rest = org === '' ? typed : typed.replaceAll(`${fold(org)}/`, '')
  return rest.trim() === '' ? typed : rest
}

const once = <T>(make: () => T): (() => T) => {
  let made: { value: T } | null = null
  return () => (made ??= { value: make() }).value
}

const oncePer = <T>(make: (key: string) => T): ((key: string) => T) => {
  const made = new Map<string, T>()
  return (key) => {
    const before = made.get(key)
    if (before !== undefined) return before
    const value = make(key)
    made.set(key, value)
    return value
  }
}

/** The search of one opening. With nothing typed it lists where this person was, what goes on and what can be done here; a text finds the closest first, and what is found keeps its id from one letter to the next. */
export const searchOf = (source: Source): ((text: string) => readonly PaletteItem[]) => {
  const index = once(() => indexOf(source))
  const start = once(() => startOf(source, index()))
  const tabsOf = oncePer((repo) => repoTabEntries(repo, source.org))
  return (text) => {
    const query = readQuery(withoutOwner(text, source.org))
    if (query.words.length === 0) return start()
    const { entries } = index()
    const rowsOf = (all: Iterable<Entry>): PaletteItem[] =>
      rank(all, query, MOST).map((entry) => explained(query, entry))
    if (source.onlyRepos) return rowsOf(entries.values())
    const link = linkEntry(text, source.org, (id) => entries.get(id))
    if (link) return [link.item]
    const nothing = once(() => rank(entries.values(), query, 1).length === 0)
    const also = [
      ...guessesIn(source, index(), query, () => (nothing() ? source.lastRepo : '')),
      ...reposWithTabs(index(), query).flatMap(tabsOf),
    ]
    const all = also.length > 0 ? keyed([...also, ...entries.values()]) : entries
    const found = rowsOf(all.values())
    return [...found, ...furtherItems(text.trim(), found.length === 0)]
  }
}
