import { useDeferredValue, useMemo, useSyncExternalStore } from 'react'
import { refClassOf } from '../lib/refClass'
import type { RunSummary } from '../model/types'
import { filterKey, onShared, saying, shared } from './address'
import { heldAlone, showsOne } from './narrow'
import { routeOf, useScopeRepo, type Route } from './route'
import { replaceSearch, useSearch } from './urlState'

export const variableKeys = ['repo', 'workflow', 'branch', 'event', 'actor', 'ref'] as const
export type VarKey = (typeof variableKeys)[number]
export type Variables = Record<VarKey, string[]>

export const variableLabel: Record<VarKey, string> = {
  repo: 'Repository',
  workflow: 'Workflow',
  branch: 'Branch',
  event: 'Event',
  actor: 'Actor',
  ref: 'Branch type',
}

export const readVariables = (search: string): Variables => {
  const q = new URLSearchParams(search)
  const get = (k: VarKey) => q.getAll(filterKey(k)).filter(Boolean)
  return {
    repo: get('repo'),
    workflow: get('workflow'),
    branch: get('branch'),
    event: get('event'),
    actor: get('actor'),
    ref: get('ref'),
  }
}

export const writeVariable = (q: URLSearchParams, key: VarKey, values: string[]): void => {
  q.delete(filterKey(key))
  for (const v of values) q.append(filterKey(key), v)
}

export const setVariable = (key: VarKey, values: string[]): void =>
  replaceSearch((q) => writeVariable(q, key, values))

export const clearVariables = (): void =>
  replaceSearch((q) => {
    for (const k of variableKeys) q.delete(filterKey(k))
  })

/** The variables as written in the URL, for the controls that edit them. */
export const useUrlVariables = (): Variables => {
  const search = useSearch()
  return useMemo(() => readVariables(search), [search])
}

/** The variables every page reads: the URL variables with the repository fixed by the open repository scope. */
export const useVariables = (): Variables => {
  const url = useUrlVariables()
  const scope = useScopeRepo()
  return useMemo(() => (scope ? { ...url, repo: [scope] } : url), [url, scope])
}

const firstRepo = (): string => new URLSearchParams(shared()).get(filterKey('repo')) ?? ''

/** The first repository in the filter of every page, also where the page on screen does not obey it. */
export const useFilterRepo = (): string => useSyncExternalStore(onShared, firstRepo, () => '')

const alone = (): string => heldAlone(shared())

/** The route of a place, narrowed by the filters that hold one value alone where its page shows one or all. It follows them in the background, as the page follows its place. */
export const useNarrowed = (at: string): Route => {
  const held = useDeferredValue(useSyncExternalStore(onShared, alone))
  return useMemo(() => {
    const route = routeOf(at)
    return held && showsOne(route) ? routeOf(saying(at, held)) : route
  }, [at, held])
}

export const activeCount = (v: Variables): number => variableKeys.filter((k) => v[k].length > 0).length

const oneOf = (picked: string[], value: string | undefined): boolean =>
  picked.length === 0 || (value !== undefined && picked.includes(value))

export const matchesRepo = (repo: string, v: Variables): boolean => oneOf(v.repo, repo)

export const matchesRun = (r: RunSummary, v: Variables): boolean =>
  oneOf(v.repo, r.repo) &&
  oneOf(v.workflow, r.workflow) &&
  oneOf(v.branch, r.branch) &&
  oneOf(v.event, r.event) &&
  oneOf(v.actor, r.actor) &&
  oneOf(v.ref, refClassOf(r))
