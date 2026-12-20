import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { QueryStatus } from '@reduxjs/toolkit/query'
import { api } from '../api/api'
import { getPrefs } from '../lib/prefs'
import type { AppConfig } from '../model/types'
import { useConfig } from './config'
import { useAppDispatch, useAppStore } from './hooks'
import { refreshLock, settle } from './refreshLock'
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

const MAX_SCOPES = 25

/** The repositories whose data a mounted view is reading, from the live query subscriptions. */
export const viewedRepos = (s: RootState): string[] => {
  const repos = new Set<string>()
  for (const [key, subs] of Object.entries(s.api.subscriptions)) {
    if (!subs || Object.keys(subs).length === 0) continue
    const arg: unknown = s.api.queries[key]?.originalArgs
    if (typeof arg === 'object' && arg !== null && 'repo' in arg && typeof arg.repo === 'string' && arg.repo)
      repos.add(arg.repo)
  }
  return [...repos].toSorted().slice(0, MAX_SCOPES)
}

let inFlight: Promise<void> | null = null

/** Asks a server that reads GitHub on demand to sync the viewed repositories once, then refetches every live query; other servers just refetch. */
const syncAndRefetch = (dispatch: AppDispatch, state: RootState, config: AppConfig): Promise<void> => {
  const refetch = () => void dispatch(api.util.invalidateTags(['Live']))
  if (config.sync === undefined) {
    refetch()
    return Promise.resolve()
  }
  if (inFlight) return inFlight
  const done = dispatch(api.endpoints.refresh.initiate({ repos: viewedRepos(state) }))
    .unwrap()
    .then(
      () => undefined,
      () => {
        refetch()
      },
    )
    .finally(() => {
      inFlight = null
    })
  inFlight = done
  return done
}

/** Syncs the viewed repositories and refetches on the chosen interval, pausing while the tab is hidden. */
export const useRefreshTimer = (): void => {
  const dispatch = useAppDispatch()
  const store = useAppStore()
  const config = useConfig()
  const interval = useRefresh(defaultRefresh(config))
  useEffect(() => {
    const ms = refreshMs[interval]
    if (ms === 0) return undefined
    const timer = setInterval(() => {
      if (!document.hidden) void syncAndRefetch(dispatch, store.getState(), config)
    }, ms)
    return () => clearInterval(timer)
  }, [interval, dispatch, store, config])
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
  return useCallback(() => {
    let synced: Promise<void> = Promise.resolve()
    refreshLock.run(
      () => {
        synced = syncAndRefetch(dispatch, store.getState(), config)
      },
      () => synced.then(() => settle(() => pendingKeys(store.getState()))),
    )
  }, [dispatch, store, config])
}

/** True only while a click refresh is settling; background polling never shows as busy. */
export const useRefreshBusy = (): boolean =>
  useSyncExternalStore(refreshLock.subscribe, refreshLock.isBusy, refreshLock.isBusy)
