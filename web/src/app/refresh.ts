import { useCallback, useEffect, useRef, useSyncExternalStore } from 'react'
import { QueryStatus } from '@reduxjs/toolkit/query'
import { readAgain, readShown } from '../api/answers'
import { api, type RunKey } from '../api/api'
import { useRepoList } from '../features/fleet/api'
import { isLocalRepo } from '../features/fleet/derive'
import { getPrefs } from '../lib/prefs'
import { whileSeen } from '../lib/whileSeen'
import type { AppConfig } from '../model/types'
import { place } from './address'
import { useConfig } from './config'
import { useAppDispatch, useAppStore } from './hooks'
import { refreshLock, settle } from './refreshLock'
import { repoOf, routeOf, type Route } from './route'
import type { AppDispatch, RootState } from './store'
import { replaceSearch, useSearch } from './urlState'

export const refreshIntervals = ['off', '5s', '10s', '30s', '1m'] as const
export type Refresh = (typeof refreshIntervals)[number]

const PARAM = 'refresh'

export const refreshMs: Record<Refresh, number> = {
  off: 0,
  '5s': 5000,
  '10s': 10_000,
  '30s': 30_000,
  '1m': 60_000,
}

export const refreshLabel: Record<Refresh, string> = {
  off: 'Off',
  '5s': '5s',
  '10s': '10s',
  '30s': '30s',
  '1m': '1m',
}

export const isRefresh = (v: unknown): v is Refresh => refreshIntervals.some((r) => r === v)

export const readRefresh = (search: string, fallback: Refresh): Refresh => {
  const v = new URLSearchParams(search).get(PARAM)
  if (isRefresh(v)) return v
  const stored = getPrefs().refresh
  return isRefresh(stored) ? stored : fallback
}

export const setRefresh = (r: Refresh): void => replaceSearch((q) => q.set(PARAM, r))

export const useRefresh = (fallback: Refresh): Refresh => readRefresh(useSearch(), fallback)

/** Auto refresh starts off in demo and on a local server that reads GitHub on demand, else every minute. */
export const defaultRefresh = (config: Pick<AppConfig, 'mode' | 'sync'>): Refresh =>
  config.mode === 'demo' || config.sync === 'on-demand' ? 'off' : '1m'

/** True when the server reads GitHub only when asked, so a timer-driven read is the person's choice. */
export const isOnDemand = (config: Pick<AppConfig, 'sync'>): boolean => config.sync === 'on-demand'

/** The most repositories the server syncs in one call. */
export const SYNC_BATCH = 25

/** The repositories a refresh reads from GitHub: the one the page is about, else every followed one in view. */
export const refreshScope = (route: Route, followed: readonly string[]): string[] => {
  const repo = repoOf(route)
  return (repo ? [repo] : followed).filter((r) => !isLocalRepo(r))
}

/** The calls of one refresh: every repository in groups the server accepts, after one with no repository, which looks for new ones, unless the page is about a single repository. */
export const refreshCalls = (route: Route, followed: readonly string[]): string[][] => {
  const repos = refreshScope(route, followed)
  const groups = Array.from({ length: Math.ceil(repos.length / SYNC_BATCH) }, (_, i) =>
    repos.slice(i * SYNC_BATCH, (i + 1) * SYNC_BATCH),
  )
  return repoOf(route) ? groups : [[], ...groups]
}

/** One call of a refresh: the repositories whose runs are listed again, or the one run that is read again. */
export type RefreshCall = string[] | RunKey

/** The calls of one refresh of the page at `route`, for the piece it shows only: its run on the page of a run, no list on that of a pull request, else what `refreshCalls` says. */
export const callsOf = (route: Route, followed: readonly string[]): RefreshCall[] => {
  if (route.name === 'pr') return []
  if (route.name !== 'run') return refreshCalls(route, followed)
  const { repo, id, attempt } = route
  return isLocalRepo(repo) ? [] : [{ repo, id, attempt }]
}

type Refreshing = { done: Promise<void>; asked: boolean }

let inFlight: Refreshing | null = null

/** Has a server that reads GitHub on demand make `calls` one after the other, and reads the page again after each; other servers are just read again. A person who `asked` gets every answer on screen from GitHub, a timer what the server has. */
export const syncAndRefetch = (
  dispatch: AppDispatch,
  config: Pick<AppConfig, 'sync'>,
  calls: readonly RefreshCall[],
  asked = false,
): Promise<void> => {
  const refetch = () => dispatch(readShown())
  const last = asked ? () => dispatch(readAgain('fresh')) : refetch
  if (config.sync === undefined) {
    last()
    return Promise.resolve()
  }
  if (inFlight && (inFlight.asked || !asked)) return inFlight.done
  const step = async (call: RefreshCall, i: number): Promise<void> => {
    const arg = Array.isArray(call)
      ? { repos: call }
      : { repos: [call.repo], run: { id: call.id, attempt: call.attempt }, asked }
    await dispatch(api.endpoints.refresh.initiate(arg))
    if (i < calls.length - 1) refetch()
  }
  const done = calls
    .reduce<Promise<void>>(
      (before, call, i) => before.then(() => step(call, i)),
      inFlight?.done ?? Promise.resolve(),
    )
    .then(last)
    .finally(() => {
      if (inFlight?.done === done) inFlight = null
    })
  inFlight = { done, asked }
  return done
}

/** Says what a refresh of the page on screen has to ask the server for, read at the moment it is asked. */
const useRefreshCalls = (): (() => RefreshCall[]) => {
  const followed = useRepoList()
  return useCallback(() => callsOf(routeOf(place()), followed), [followed])
}

/** Syncs the repositories in view and refetches on the chosen interval, pausing while the tab is hidden; a fleet larger than one call takes its groups in turn. */
export const useRefreshTimer = (): void => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  const callsNow = useRefreshCalls()
  const turn = useRef(0)
  useEffect(() => {
    const ms = refreshMs[interval]
    if (ms === 0) return undefined
    const timer = setInterval(() => {
      if (document.hidden) return
      const calls = callsNow()
      const groups = calls.filter((c) => !Array.isArray(c) || c.length > 0)
      const group = groups[turn.current % Math.max(groups.length, 1)]
      turn.current += 1
      void syncAndRefetch(dispatch, config, group ? [group] : calls)
    }, ms)
    return () => clearInterval(timer)
  }, [interval, dispatch, config, callsNow])
}

/** The interval of a poll that reads GitHub: on a local on-demand server only the auto-refresh the person picked, else `base`. */
export const useLivePollMs = (base: number): number => {
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  return isOnDemand(config) ? refreshMs[interval] : base
}

/** How often what is open and goes on is read where GitHub is read on demand; most of those reads come back unchanged and cost nothing. */
const OPEN_MS = 15_000
const JUST_READ_MS = 5_000

const useWhileOpen = (repo: string, goesOn: boolean, read: () => void): void => {
  const config = useConfig()
  const alone = useRefresh(defaultRefresh(config)) === 'off'
  const wanted = goesOn && alone && isOnDemand(config) && !isLocalRepo(repo)
  useEffect(
    function readWhileItGoesOn() {
      return wanted ? whileSeen(read, OPEN_MS) : undefined
    },
    [wanted, read],
  )
}

/** Keeps an open run that goes on current on a server that reads GitHub on demand: that run alone, while its tab is on screen, unless the person picked an interval for the whole page. */
export const useOpenRun = ({ repo, id, attempt }: RunKey, goesOn: boolean): void => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const read = useCallback(
    () => void syncAndRefetch(dispatch, config, [{ repo, id, attempt }]),
    [dispatch, config, repo, id, attempt],
  )
  useWhileOpen(repo, goesOn, read)
}

/** Keeps an open pull request whose checks go on current in the same way; the server asks GitHub behind each answer that the page reads again. */
export const useOpenPull = (repo: string, goesOn: boolean): void => {
  const dispatch = useAppDispatch()
  const read = useCallback(() => dispatch(readShown(JUST_READ_MS)), [dispatch])
  useWhileOpen(repo, goesOn, read)
}

const pendingKeys = (s: RootState): ReadonlySet<string> =>
  new Set(
    Object.entries(s.api.queries)
      .filter(([, q]) => q?.status === QueryStatus.pending)
      .map(([key]) => key),
  )

/** A click refresh: GitHub is asked for what is on screen, and a click while the previous one settles is ignored (capped, see refreshLock). */
export const useRefreshNow = (): (() => void) => {
  const dispatch = useAppDispatch()
  const store = useAppStore()
  const config = useConfig()
  const callsNow = useRefreshCalls()
  return useCallback(() => {
    let synced: Promise<void> = Promise.resolve()
    refreshLock.run(
      () => {
        synced = syncAndRefetch(dispatch, config, callsNow(), true)
      },
      () => synced.then(() => settle(() => pendingKeys(store.getState()))),
    )
  }, [dispatch, store, config, callsNow])
}

/** True only while a click refresh is settling; background polling never shows as busy. */
export const useRefreshBusy = (): boolean =>
  useSyncExternalStore(refreshLock.subscribe, refreshLock.isBusy, refreshLock.isBusy)
