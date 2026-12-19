import { useMemo } from 'react'
import { useDispatch, useSelector, useStore } from 'react-redux'
import { parseRoute, useHash, type Route } from './route'
import type { AppDispatch, AppStore, RootState } from './store'

export const useAppDispatch = useDispatch.withTypes<AppDispatch>()
export const useAppSelector = useSelector.withTypes<RootState>()
export const useAppStore = useStore.withTypes<AppStore>()

/** The route of the location hash, parsed once per hash change. */
export const useCurrentRoute = (): Route => {
  const hash = useHash()
  return useMemo(() => parseRoute(hash), [hash])
}
