import { readStored, writeStored } from '../../app/persist'
import { href, parseRoute, runHref } from '../../app/route'
import type { AppStore } from '../../app/store'
import { whenIdle } from '../../lib/idle'
import { isPlainRecord } from '../../lib/record'
import type { Queries } from '../context/held'
import { knownIn, type Known } from './known'
import { prEntry, runEntry } from './things'

const KEY = 'mitoshi-recent'
const MOST = 12

/** A place somebody opened: its address and, for a run or a pull request, what it was called then. */
export type Place = Name & { to: string }

type Name = { label?: string; detail?: string; own?: number }

/** The address of what an address shows, without its tab, its filters and what is open in it; null where nobody goes back to. */
export const placeOf = (hash: string): string | null => {
  const route = parseRoute(hash)
  switch (route.name) {
    case 'login':
    case 'setup':
    case 'notfound':
      return null
    case 'run':
      return runHref(route)
    case 'pr':
      return href({ name: 'pr', repo: route.repo, number: route.number })
    case 'repo':
      return route.workflow
        ? href({ name: 'repo', repo: route.repo, tab: 'workflows', workflow: route.workflow })
        : href({ name: 'repo', repo: route.repo, tab: 'overview' })
    default:
      return href(route).split('?')[0] ?? null
  }
}

const text = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null)

const placeIn = (v: unknown): Place[] => {
  const to = isPlainRecord(v) ? text(v['to']) : null
  if (to === null || !isPlainRecord(v) || placeOf(to) !== to) return []
  const label = text(v['label'])
  const detail = text(v['detail'])
  const own = v['own']
  return [
    {
      to,
      ...(label === null ? {} : { label }),
      ...(detail === null ? {} : { detail }),
      ...(typeof own === 'number' ? { own } : {}),
    },
  ]
}

/** The places a stored text stands for; what is damaged is left out. */
export const parsePlaces = (stored: string | null): Place[] => {
  if (stored === null) return []
  try {
    const v: unknown = JSON.parse(stored)
    return Array.isArray(v) ? v.flatMap(placeIn).slice(0, MOST) : []
  } catch {
    return []
  }
}

/** The places opened lately, the last one first. */
export const readPlaces = (): Place[] => parsePlaces(readStored(KEY))

/** The list with a place in front, once, under the name it has now or the one it had before. */
export const withPlace = (places: readonly Place[], place: Place): Place[] =>
  [{ ...places.find((p) => p.to === place.to), ...place }, ...places.filter((p) => p.to !== place.to)].slice(
    0,
    MOST,
  )

/** The list with a name for one of its places; the order stays. */
export const withName = (places: readonly Place[], to: string, name: Name): Place[] =>
  places.map((place) => (place.to === to ? { ...place, ...name } : place))

const called = (to: string, { runs, prs }: Known): Name => {
  const route = parseRoute(to)
  const run = route.name === 'run' ? runs.find((r) => r.id === route.id && r.repo === route.repo) : undefined
  const pr =
    route.name === 'pr' ? prs.find((p) => p.number === route.number && p.repo === route.repo) : undefined
  const item = run ? runEntry(run, '', 0).item : pr ? prEntry(pr, '', 0).item : null
  return item
    ? {
        label: item.label,
        ...(item.detail ? { detail: item.detail } : {}),
        ...(item.own ? { own: item.own } : {}),
      }
    : {}
}

const write = (places: readonly Place[]): void => writeStored(KEY, JSON.stringify(places))

const isNamed = (to: string): boolean => to.startsWith('#/run/') || to.startsWith('#/pr/')

const name = (to: string, queries: Queries): void => {
  if (isNamed(to)) write(withName(readPlaces(), to, called(to, knownIn(queries))))
}

/** Remembers from now on every place that is left, in this browser only. */
export const keepPlaces = (store: AppStore): (() => void) => {
  let at = placeOf(location.hash)
  const queries = () => store.getState().api.queries
  const onMove = (): void => {
    const left = at
    at = placeOf(location.hash)
    if (left === null || left === at) return
    write(withPlace(readPlaces(), { to: left }))
    whenIdle(() => name(left, queries()))
  }
  const onLeave = (): void => {
    if (at === null) return
    write(withPlace(readPlaces(), { to: at }))
    name(at, queries())
  }
  addEventListener('hashchange', onMove)
  addEventListener('pagehide', onLeave)
  return () => {
    removeEventListener('hashchange', onMove)
    removeEventListener('pagehide', onLeave)
  }
}
