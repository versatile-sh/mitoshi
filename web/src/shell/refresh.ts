import { useEffect } from 'react'
import { api } from '../api/api'
import { useAppDispatch } from '../app/hooks'
import { refreshMs, useRefresh, type Refresh } from '../app/refresh'
import type { AppConfig } from '../model/types'

export const defaultRefresh = (mode: AppConfig['mode']): Refresh => (mode === 'demo' ? 'off' : '30s')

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
