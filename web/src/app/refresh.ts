import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { QueryStatus } from '@reduxjs/toolkit/query'
import { api } from '../api/api'
import { getPrefs } from '../lib/prefs'
import type { AppConfig } from '../model/types'
import { useAppDispatch, useAppStore } from './hooks'
import { refreshLock, settle } from './refreshLock'
import type { RootState } from './store'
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

export const defaultRefresh = (mode: AppConfig['mode']): Refresh => (mode === 'demo' ? 'off' : '1m')

/** Refetches every live-tagged query on the chosen interval, pausing while the tab is hidden. */
export const useRefreshTimer = (mode: AppConfig['mode']): void => {
  const dispatch = useAppDispatch()
  const interval = useRefresh(defaultRefresh(mode))
  useEffect(() => {
    const ms = refreshMs[interval]
    if (ms === 0) return undefined
    const timer = setInterval(() => {
      if (!document.hidden) void dispatch(api.util.invalidateTags(['Live']))
    }, ms)
    return () => clearInterval(timer)
  }, [interval, dispatch])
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
  return useCallback(() => {
    refreshLock.run(
      () => void dispatch(api.util.invalidateTags(['Live'])),
      () => settle(() => pendingKeys(store.getState())),
    )
  }, [dispatch, store])
}

/** True only while a click refresh is settling; background polling never shows as busy. */
export const useRefreshBusy = (): boolean =>
  useSyncExternalStore(refreshLock.subscribe, refreshLock.isBusy, refreshLock.isBusy)
