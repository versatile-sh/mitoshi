import { useCallback, useEffect, useMemo, useRef, useSyncExternalStore } from 'react'
import { QueryStatus } from '@reduxjs/toolkit/query'
import { api } from '../api/api'
import { useRepoList } from '../features/fleet/api'
import { isLocalRepo } from '../features/fleet/derive'
import { getPrefs } from '../lib/prefs'
import type { AppConfig } from '../model/types'
import { useConfig } from './config'
import { useAppDispatch, useAppStore, useCurrentRoute } from './hooks'
import { refreshLock, settle } from './refreshLock'
import { repoOf, type Route } from './route'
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

let inFlight: Promise<void> | null = null

/** Has a server that reads GitHub on demand make `calls` one after the other, each of which refetches every live query; other servers just refetch. */
export const syncAndRefetch = (
  dispatch: AppDispatch,
  config: Pick<AppConfig, 'sync'>,
  calls: readonly string[][],
): Promise<void> => {
  const refetch = () => void dispatch(api.util.invalidateTags(['Live']))
  if (config.sync === undefined) {
    refetch()
    return Promise.resolve()
  }
  if (inFlight) return inFlight
  const step = async (repos: string[]): Promise<void> => {
    try {
      await dispatch(api.endpoints.refresh.initiate({ repos })).unwrap()
    } catch {
      refetch()
    }
  }
  const done = calls
    .reduce<Promise<void>>((before, repos) => before.then(() => step(repos)), Promise.resolve())
    .finally(() => {
      inFlight = null
    })
  inFlight = done
  return done
}

/** What a refresh of the page on screen has to ask the server for. */
const useRefreshCalls = (): string[][] => {
  const route = useCurrentRoute()
  const followed = useRepoList()
  return useMemo(() => refreshCalls(route, followed), [route, followed])
}

/** Syncs the repositories in view and refetches on the chosen interval, pausing while the tab is hidden; a fleet larger than one call takes its groups in turn. */
export const useRefreshTimer = (): void => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  const calls = useRefreshCalls()
  const turn = useRef(0)
  useEffect(() => {
    const ms = refreshMs[interval]
    if (ms === 0) return undefined
    const groups = calls.filter((c) => c.length > 0)
    const timer = setInterval(() => {
      if (document.hidden) return
      const group = groups[turn.current % Math.max(groups.length, 1)]
      turn.current += 1
      void syncAndRefetch(dispatch, config, group ? [group] : [[]])
    }, ms)
    return () => clearInterval(timer)
  }, [interval, dispatch, config, calls])
}

/** The interval of a poll that reads GitHub: on a local on-demand server only the auto-refresh the person picked, else `base`. */
export const useLivePollMs = (base: number): number => {
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  return isOnDemand(config) ? refreshMs[interval] : base
}

/** True while a running view would go stale: the server reads GitHub on demand and auto refresh is off. */
export const useNeedsRefresh = (): boolean => {
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  return isOnDemand(config) && interval === 'off'
}

const pendingKeys = (s: RootState): ReadonlySet<string> =>
  new Set(
    Object.entries(s.api.queries)
      .filter(([, q]) => q?.status === QueryStatus.pending)
      .map(([key]) => key),
  )

/** A click refresh: one invalidation per click, ignored while the previous one settles (capped, see refreshLock). */
export const useRefreshNow = (): (() => void) => {
  const dispatch = useAppDispatch()
  const store = useAppStore()
  const config = useConfig()
  const calls = useRefreshCalls()
  return useCallback(() => {
    let synced: Promise<void> = Promise.resolve()
    refreshLock.run(
      () => {
        synced = syncAndRefetch(dispatch, config, calls)
      },
      () => synced.then(() => settle(() => pendingKeys(store.getState()))),
    )
  }, [dispatch, store, config, calls])
}

/** True only while a click refresh is settling; background polling never shows as busy. */
export const useRefreshBusy = (): boolean =>
  useSyncExternalStore(refreshLock.subscribe, refreshLock.isBusy, refreshLock.isBusy)
