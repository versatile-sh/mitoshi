import { useEffect } from 'react'
import { QueryStatus } from '@reduxjs/toolkit/query'
import { api } from '../api/api'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { refreshMs, useRefresh, type Refresh } from '../app/refresh'
import type { AppConfig } from '../model/types'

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

export const useRefreshNow = (): (() => void) => {
  const dispatch = useAppDispatch()
  return () => {
    void dispatch(api.util.invalidateTags(['Live']))
  }
}

/** True while any query is fetching, including background refetches that keep their data on screen. */
export const useAnyFetching = (): boolean =>
  useAppSelector((s) => Object.values(s.api.queries).some((q) => q?.status === QueryStatus.pending))
