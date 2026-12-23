import { place } from './address'
import { parseRoute, repoOf } from './route'
import type { AppStore } from './store'
import { setDrawer, setRepo } from './uiSlice'

/** Remembers the repository of the location hash and closes the menu drawer on load and on every navigation. */
export const syncRouteToStore = (store: AppStore): (() => void) => {
  const apply = () => {
    const route = parseRoute(place())
    const repo = repoOf(route)
    if (repo && repo !== store.getState().ui.repo) store.dispatch(setRepo(repo))
    store.dispatch(setDrawer(false))
  }
  apply()
  addEventListener('hashchange', apply)
  return () => removeEventListener('hashchange', apply)
}
