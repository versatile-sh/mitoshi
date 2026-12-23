import { useMemo } from 'react'
import { narrowedBy, showsOne } from './narrow'
import { repoOf, useRouteFact, type RepoTab, type Route } from './route'
import { useSearch } from './urlState'
import { readVariables, variableKeys, type VarKey } from './variables'

/** The variable keys of one open repository: every key but the repository itself. */
export const repoVariableKeys: VarKey[] = variableKeys.filter((k) => k !== 'repo')

const filtered: ReadonlySet<RepoTab> = new Set(['runs', 'insights', 'failures', 'logs', 'trends'])

/** Whether a tab of an open repository reads the variables, so its header shows the chips. */
export const readsVariables = (tab: RepoTab): boolean => filtered.has(tab)

const KEYS: Partial<Record<Route['name'], readonly VarKey[]>> = {
  repos: ['repo'],
  prs: ['repo'],
  runs: [...variableKeys],
  failures: ['repo', 'workflow'],
  pick: ['repo', 'workflow'],
  overview: [...variableKeys],
}

/** The variable keys the shell bar offers for a route; an open repository carries its own in its header. */
export const variablesFor = (route: Route): readonly VarKey[] => KEYS[route.name] ?? narrowedBy(route)

/** The React key of a page: one that lists the repositories of an organization begins anew with another one, so nothing it says is of the one before. */
export const orgKey = (route: Route, org: string): string | undefined =>
  variablesFor(route).length > 0 ? org : undefined

const NONE: readonly VarKey[] = []

/** The filters a page obeys, whether their chips stand in the bar of the shell or in the header of an open repository. */
export const filtersOf = (route: Route): readonly VarKey[] =>
  route.name !== 'repo' ? variablesFor(route) : readsVariables(route.tab) ? repoVariableKeys : NONE

/** What a filter says of its page: one that shows one or all follows no more than one value, so it shows all while several are picked. */
export const followed = (held: string[], single: boolean): string[] => (single && held.length > 1 ? [] : held)

/** The repositories a page shows alone: the one it is of, else those of the filter in `common` that it obeys; none where it shows every followed one. */
export const heldRepos = (route: Route, common: string): string[] => {
  const repo = repoOf(route)
  if (repo) return [repo]
  return variablesFor(route).includes('repo') ? followed(readVariables(common).repo, showsOne(route)) : []
}

/** The same for the page on screen. */
export const useHeldRepos = (): string[] => {
  const common = useSearch()
  const held = useRouteFact((route) => heldRepos(route, common).join(' '))
  return useMemo(() => held.split(' ').filter(Boolean), [held])
}

/** The only repository the page on screen shows, or null when it shows more. */
export const useOnlyRepo = (): string | null => {
  const [repo = null, ...more] = useHeldRepos()
  return more.length === 0 ? repo : null
}
