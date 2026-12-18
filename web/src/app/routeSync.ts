import { parseRoute, repoOf } from './route'
import type { AppStore } from './store'
import { selectJob, setDrawer, setRepo } from './uiSlice'

/** Mirrors the location hash into the store on load and on every navigation. */
export const syncRouteToStore = (store: AppStore): (() => void) => {
  const apply = () => {
    const route = parseRoute(location.hash, store.getState().ui.repo)
    const repo = repoOf(route)
    if (repo && repo !== store.getState().ui.repo) store.dispatch(setRepo(repo))
    if (route.name === 'run' && route.job !== undefined) store.dispatch(selectJob(route.job))
    store.dispatch(setDrawer(false))
  }
  apply()
  addEventListener('hashchange', apply)
  return () => removeEventListener('hashchange', apply)
}
