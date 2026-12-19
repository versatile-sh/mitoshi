import { useMemo } from 'react'
import { useDispatch, useSelector, useStore } from 'react-redux'
import { parseRoute, useHash, type Route } from './route'
import type { AppDispatch, AppStore, RootState } from './store'

export const useAppDispatch = useDispatch.withTypes<AppDispatch>()
export const useAppSelector = useSelector.withTypes<RootState>()
export const useAppStore = useStore.withTypes<AppStore>()

/** The route of the location hash, parsed once per hash change.
 * The remembered repository only stands in for a legacy alias, so it is read, not subscribed to. */
export const useCurrentRoute = (): Route => {
  const store = useAppStore()
  const hash = useHash()
  return useMemo(() => parseRoute(hash, store.getState().ui.repo), [hash, store])
}
