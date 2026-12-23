import { own } from '../lib/own'
import { addressOf, editPlace, filterKey, pathOf, queryOf, readable, saying, sharedOf } from './address'
import type { Route } from './route'

const narrowKeys = ['repo', 'workflow', 'ref'] as const
/** A filter that a page may obey with one value alone: it shows what has that value, or all. */
export type NarrowKey = (typeof narrowKeys)[number]

/** The one repository, the one workflow and the one branch type a page is narrowed to; it shows all of what is left out. */
export type Scope = { only?: string; workflow?: string; ref?: string }

const BY_REPO: readonly NarrowKey[] = ['repo']
const BY_WORKFLOW: readonly NarrowKey[] = ['repo', 'workflow']

const pages: Partial<Record<Route['name'], readonly NarrowKey[]>> = {
  e2e: BY_REPO,
  flaky: BY_REPO,
  profile: BY_REPO,
  interface: BY_REPO,
  trends: BY_WORKFLOW,
  queue: BY_REPO,
  cost: narrowKeys,
  delivery: BY_REPO,
  tuning: BY_WORKFLOW,
}

/** The filters that the pages under one head of an address obey with one value each. */
export const narrowKeysOf = (head: string): readonly NarrowKey[] => own(pages, head) ?? []

/** The filters of a page that shows one or all; caches and artifacts are kept by repository, whatever the workflow, and the history of a test is of one repository. */
export const narrowedBy = (route: Route): readonly NarrowKey[] => {
  if (route.name === 'e2e' && 'test' in route) return []
  return route.name === 'tuning' && route.tab === 'storage' ? BY_REPO : narrowKeysOf(route.name)
}

/** Whether a page shows one repository or all of them: with several in the filter it shows all. */
export const showsOne = (route: Route): boolean => narrowedBy(route).length > 0

/** The one value a filter holds, or nothing when it holds none or several; `common` is the part of an address every page has in common. */
export const oneIn = (common: URLSearchParams, key: NarrowKey): string | undefined => {
  const held = common.getAll(filterKey(key)).filter(Boolean)
  return held.length === 1 ? held[0] : undefined
}

/** What the filters in `keys` narrow a page to. */
export const scopeIn = (common: URLSearchParams, keys: readonly NarrowKey[]): Scope => {
  const held = (key: NarrowKey): string | undefined => (keys.includes(key) ? oneIn(common, key) : undefined)
  const [only, workflow, ref] = narrowKeys.map(held)
  return { ...(only ? { only } : {}), ...(workflow ? { workflow } : {}), ...(ref ? { ref } : {}) }
}

const said = (key: NarrowKey, value: string | null | undefined): string[] =>
  value ? [new URLSearchParams({ [filterKey(key)]: value }).toString()] : []

/** A place as people read it, which says itself what its page is narrowed to. */
export const narrowedTo = (to: string, { only, workflow, ref }: Scope): string =>
  readable(saying(to, [...said('repo', only), ...said('workflow', workflow), ...said('ref', ref)].join('&')))

/** The filters that hold one value alone, out of `shared`, as a query. */
export const heldAlone = (shared: string): string => {
  const common = new URLSearchParams(shared)
  return narrowKeys.flatMap((key) => said(key, oneIn(common, key))).join('&')
}

const headOf = (to: string): string => pathOf(to).slice(1)

const without = (to: string, names: readonly string[]): string =>
  names.length === 0
    ? to
    : editPlace(to, (q) => {
        for (const name of names) q.delete(name)
      })

/** A page under the filters of every page, where an address from before names the repository or the workflow as its own. */
export const underFilter = (to: string): string => {
  const query = queryOf(to)
  const keys = narrowKeysOf(headOf(to)).filter((key) => query.get(key))
  const moved = keys.flatMap((key) => said(key, query.get(key))).join('&')
  return moved ? saying(without(to, keys), moved) : to
}

const kept: Readonly<Record<string, Readonly<Record<string, readonly NarrowKey[]>>>> = {
  delivery: { deploy: BY_REPO },
  tests: { spec: BY_REPO },
  tuning: { edit: BY_WORKFLOW },
}

/** A place without what its page kept for one repository or one workflow, such as a test file or the changes of a model, once such a filter is among the `changed` ones or holds no single value. */
export const withoutStale = (to: string, changed: ReadonlySet<string>): string => {
  const query = queryOf(to)
  const chosen = Object.entries(own(kept, headOf(to)) ?? {}).filter(([name]) => query.has(name))
  if (chosen.length === 0) return to
  const common = sharedOf(addressOf(to))
  const isStale = (key: NarrowKey): boolean => changed.has(filterKey(key)) || !oneIn(common, key)
  return without(
    to,
    chosen.filter(([, keys]) => keys.some(isStale)).map(([name]) => name),
  )
}
