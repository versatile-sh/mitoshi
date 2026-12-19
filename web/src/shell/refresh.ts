import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { QueryStatus } from '@reduxjs/toolkit/query'
import { api } from '../api/api'
import { useAppDispatch, useAppStore } from '../app/hooks'
import { refreshMs, useRefresh, type Refresh } from '../app/refresh'
import type { RootState } from '../app/store'
import type { AppConfig } from '../model/types'
import { refreshLock, settle } from './refreshLock'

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
